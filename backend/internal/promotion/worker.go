package promotion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/prabhsharan1/masalamesh/backend/internal/cache"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

const (
	DefaultConsumerGroup = "promo-workers"
	DefaultReclaimIdle   = 30 * time.Second
)

// Worker consumes durable promotion events from promo:stream via XREADGROUP,
// validates output trust boundaries, persists idempotently to Postgres, warms
// L2/L1, broadcasts a Pub/Sub hint, and calls XACK ONLY after DB persistence.
type Worker struct {
	rdb          redis.UniversalClient
	store        model.FAQStore
	l1           *cache.L1Cache
	gate         *cache.RedisGate
	streamKey    string
	group        string
	consumerName string
	logger       *slog.Logger
	onPromoted   func(model.FAQEntry)
}

// NewWorker creates a durable Redis Stream promotion worker.
func NewWorker(
	rdb redis.UniversalClient,
	store model.FAQStore,
	l1 *cache.L1Cache,
	gate *cache.RedisGate,
	consumerName string,
	logger *slog.Logger,
	onPromoted func(model.FAQEntry),
) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	if consumerName == "" {
		consumerName = "worker-local"
	}
	return &Worker{
		rdb:          rdb,
		store:        store,
		l1:           l1,
		gate:         gate,
		streamKey:    DefaultStreamName,
		group:        DefaultConsumerGroup,
		consumerName: consumerName,
		logger:       logger,
		onPromoted:   onPromoted,
	}
}

// EnsureGroup creates the consumer group idempotently.
func (w *Worker) EnsureGroup(ctx context.Context) error {
	if w.rdb == nil {
		return errors.New("promotion worker: redis client is nil")
	}
	err := w.rdb.XGroupCreateMkStream(ctx, w.streamKey, w.group, "0").Err()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		return fmt.Errorf("promotion worker: create group: %w", err)
	}
	return nil
}

// ProcessOnce drains pending un-ACKed messages ("0") and then reads new messages (">").
// Returning processed count and first non-fatal error for deterministic testing.
func (w *Worker) ProcessOnce(ctx context.Context, block time.Duration) (int, error) {
	if err := w.EnsureGroup(ctx); err != nil {
		return 0, err
	}
	processed := 0

	// Step 1: replay any pending un-ACKed messages belonging to this consumer.
	pending, err := w.readAndHandle(ctx, "0", 0)
	processed += pending
	if err != nil {
		return processed, err
	}

	// Step 2: reclaim stale messages from crashed sibling consumers if any.
	reclaimed, err := w.reclaimStale(ctx)
	processed += reclaimed
	if err != nil && !errors.Is(err, redis.Nil) {
		w.logger.Warn("promotion worker reclaim failed", "err", err)
	}

	// Step 3: consume new entries.
	newCount, err := w.readAndHandle(ctx, ">", block)
	processed += newCount
	if err != nil {
		return processed, err
	}
	return processed, nil
}

// Run loops continuously until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	if err := w.EnsureGroup(ctx); err != nil {
		w.logger.Warn("promotion worker failed to initialize group", "err", err)
	}
	for {
		if ctx.Err() != nil {
			return
		}
		if _, err := w.ProcessOnce(ctx, 2*time.Second); err != nil && ctx.Err() == nil {
			w.logger.Warn("promotion worker cycle error", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
}

func (w *Worker) readAndHandle(ctx context.Context, startID string, block time.Duration) (int, error) {
	streams, err := w.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    w.group,
		Consumer: w.consumerName,
		Streams:  []string{w.streamKey, startID},
		Count:    20,
		Block:    block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	processed := 0
	var firstErr error
	for _, stream := range streams {
		for _, msg := range stream.Messages {
			if err := w.handleMessage(ctx, msg); err != nil {
				w.logger.Warn("promotion message kept pending for retry", "msg_id", msg.ID, "err", err)
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			processed++
		}
	}
	return processed, firstErr
}

func (w *Worker) reclaimStale(ctx context.Context) (int, error) {
	msgs, _, err := w.rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream:   w.streamKey,
		Group:    w.group,
		Consumer: w.consumerName,
		MinIdle:  DefaultReclaimIdle,
		Start:    "0-0",
		Count:    10,
	}).Result()
	if err != nil {
		return 0, err
	}
	processed := 0
	for _, msg := range msgs {
		if err := w.handleMessage(ctx, msg); err != nil {
			w.logger.Warn("reclaimed promotion message failed", "msg_id", msg.ID, "err", err)
			continue
		}
		processed++
	}
	return processed, nil
}

func (w *Worker) handleMessage(ctx context.Context, msg redis.XMessage) error {
	payloadRaw, _ := msg.Values["payload"].(string)
	if payloadRaw == "" {
		// Poison message with no payload: ACK to prevent infinite retry loop.
		return w.rdb.XAck(ctx, w.streamKey, w.group, msg.ID).Err()
	}

	var entry model.FAQEntry
	if err := json.Unmarshal([]byte(payloadRaw), &entry); err != nil {
		w.logger.Warn("dropping malformed promotion payload", "msg_id", msg.ID, "err", err)
		return w.rdb.XAck(ctx, w.streamKey, w.group, msg.ID).Err()
	}

	// LLM Output Trust Boundary: re-validate required grounded fields before DB write.
	if err := validatePromotableEntry(entry); err != nil {
		w.logger.Warn("rejecting invalid promotion payload", "msg_id", msg.ID, "err", err)
		return w.rdb.XAck(ctx, w.streamKey, w.group, msg.ID).Err()
	}

	if dStr, ok := msg.Values["distinct_ips"].(string); ok {
		if n, err := strconv.Atoi(dStr); err == nil && n > entry.DistinctIPCount {
			entry.DistinctIPCount = n
		}
	}
	entry.Promoted = true

	// Persist idempotently BEFORE calling XACK. If Postgres fails, return error
	// so the entry stays in Redis PEL for automatic replay.
	if w.store != nil {
		if _, err := w.store.UpsertPromotedFAQ(ctx, entry); err != nil {
			return fmt.Errorf("upsert promoted faq: %w", err)
		}
	}

	// Best-effort L2 + L1 warm + Pub/Sub latency hint.
	if w.gate != nil {
		_ = w.gate.SetL2(ctx, entry, cache.DefaultL2TTL)
		_ = w.gate.PublishCacheEvent(ctx, "WARM:"+entry.ClusterID)
	}
	if w.l1 != nil {
		w.l1.Put(entry)
	}
	if w.onPromoted != nil {
		w.onPromoted(entry)
	}

	return w.rdb.XAck(ctx, w.streamKey, w.group, msg.ID).Err()
}

func validatePromotableEntry(e model.FAQEntry) error {
	if strings.TrimSpace(e.ClusterID) == "" || strings.TrimSpace(e.CanonicalHash) == "" {
		return errors.New("missing cluster_id or canonical_hash")
	}
	if strings.TrimSpace(e.Answer) == "" {
		return errors.New("empty answer")
	}
	if len(e.SourceChunkIDs) == 0 {
		return errors.New("missing source_chunk_ids grounding")
	}
	if e.CorpusVersion < 1 {
		return errors.New("invalid corpus_version")
	}
	return nil
}
