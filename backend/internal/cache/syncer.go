package cache

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

const DefaultHydrateInterval = 60 * time.Second

// Syncer hydrates L1 promoted FAQs from Postgres on startup and every 60s, and
// treats Redis Pub/Sub (WARM:<cluster_id>, EVICT:<ver>) as a fast latency hint only.
type Syncer struct {
	store    model.FAQStore
	l1       *L1Cache
	rdb      redis.UniversalClient
	logger   *slog.Logger
	interval time.Duration
}

// NewSyncer creates a cache Syncer.
func NewSyncer(store model.FAQStore, l1 *L1Cache, rdb redis.UniversalClient, logger *slog.Logger) *Syncer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Syncer{
		store:    store,
		l1:       l1,
		rdb:      rdb,
		logger:   logger,
		interval: DefaultHydrateInterval,
	}
}

// HydrateOnce fetches the active corpus_version and promoted FAQs from store.
func (s *Syncer) HydrateOnce(ctx context.Context) error {
	if s.store == nil {
		return nil
	}
	ver, err := s.store.GetCorpusVersion(ctx)
	if err != nil {
		return err
	}
	entries, err := s.store.ListPromotedByVersion(ctx, ver)
	if err != nil {
		return err
	}
	s.l1.ReplaceAllPromoted(ver, entries)
	return nil
}

// Run blocks until ctx is cancelled, reconciling L1 every 60s and listening to Pub/Sub hints.
func (s *Syncer) Run(ctx context.Context) {
	if err := s.HydrateOnce(ctx); err != nil {
		s.logger.Warn("initial L1 hydration failed; continuing with empty L1", "err", err)
	}

	if s.rdb != nil {
		go s.listenPubSub(ctx)
	}

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			hCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			if err := s.HydrateOnce(hCtx); err != nil {
				s.logger.Warn("periodic L1 hydration failed", "err", err)
			}
			cancel()
		}
	}
}

func (s *Syncer) listenPubSub(ctx context.Context) {
	backoff := 250 * time.Millisecond
	for {
		if ctx.Err() != nil {
			return
		}
		sub := s.rdb.Subscribe(ctx, CacheEventsChannel)
		ch := sub.Channel()
		connected := true
		for connected {
			select {
			case <-ctx.Done():
				_ = sub.Close()
				return
			case msg, ok := <-ch:
				if !ok {
					connected = false
					break
				}
				backoff = 250 * time.Millisecond
				s.handleHint(ctx, msg.Payload)
			}
		}
		_ = sub.Close()
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
			if backoff < 5*time.Second {
				backoff *= 2
			}
		}
	}
}

func (s *Syncer) handleHint(ctx context.Context, payload string) {
	switch {
	case strings.HasPrefix(payload, "EVICT:"):
		verStr := strings.TrimPrefix(payload, "EVICT:")
		if ver, err := strconv.ParseInt(verStr, 10, 64); err == nil && ver >= 1 {
			s.l1.SetCorpusVersion(ver)
			s.logger.Info("applied EVICT hint", "corpus_version", ver)
		}
	case strings.HasPrefix(payload, "WARM:"):
		hCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if err := s.HydrateOnce(hCtx); err != nil {
			s.logger.Warn("WARM hint hydration failed", "hint", payload, "err", err)
		}
	}
}
