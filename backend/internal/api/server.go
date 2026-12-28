package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/prabhsharan1/masalamesh/backend/internal/admission"
	"github.com/prabhsharan1/masalamesh/backend/internal/cache"
	"github.com/prabhsharan1/masalamesh/backend/internal/config"
	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
	"github.com/prabhsharan1/masalamesh/backend/internal/llm"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/internal/promotion"
	"github.com/prabhsharan1/masalamesh/backend/internal/rag"
	"github.com/prabhsharan1/masalamesh/backend/internal/telemetry"
	"github.com/prabhsharan1/masalamesh/backend/internal/webmcp"
)

const (
	MaxRequestBodyBytes = 64 << 10
	EstimatedSavedToks  = 420
)

// Server wires all MasalaMesh HTTP routes defined in docs/SPEC.md.
type Server struct {
	cfg      config.Config
	corpus   *corpus.Corpus
	faqStore model.FAQStore
	resStore model.ReservationStore
	l1       *cache.L1Cache
	gate     *cache.RedisGate
	coal     *cache.Coalescer
	tracker  *promotion.Tracker
	ret      *rag.Retriever
	embedder rag.Embedder
	router   *llm.Router
	metrics  *telemetry.Metrics
	sse      *telemetry.SSEHub
	rdb      redis.UniversalClient
	logger   *slog.Logger

	// Isolated demo simulator state (global mutex + cooldown).
	simMu      sync.Mutex
	simRunning bool
	simLastRun time.Time
	simNowFn   func() time.Time
	simWG      sync.WaitGroup

	// Bounded semaphore for non-blocking async FAQ hit-count increments.
	hitSem chan struct{}
}

// Dependencies groups all Server collaborators.
type Dependencies struct {
	Config    config.Config
	Corpus    *corpus.Corpus
	FAQStore  model.FAQStore
	ResStore  model.ReservationStore
	L1        *cache.L1Cache
	Gate      *cache.RedisGate
	Coalescer *cache.Coalescer
	Tracker   *promotion.Tracker
	Retriever *rag.Retriever
	Embedder  rag.Embedder
	Router    *llm.Router
	Metrics   *telemetry.Metrics
	SSE       *telemetry.SSEHub
	Redis     redis.UniversalClient
	Logger    *slog.Logger
}

// NewServer constructs a configured HTTP Server.
func NewServer(deps Dependencies) *Server {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	metrics := deps.Metrics
	if metrics == nil {
		metrics = telemetry.NewMetrics()
	}
	sse := deps.SSE
	if sse == nil {
		sse = telemetry.NewSSEHub(deps.Config.SSEGlobalCap, deps.Config.SSEPerIPCap, metrics)
	}
	return &Server{
		cfg:      deps.Config,
		corpus:   deps.Corpus,
		faqStore: deps.FAQStore,
		resStore: deps.ResStore,
		l1:       deps.L1,
		gate:     deps.Gate,
		coal:     deps.Coalescer,
		tracker:  deps.Tracker,
		ret:      deps.Retriever,
		embedder: deps.Embedder,
		router:   deps.Router,
		metrics:  metrics,
		sse:      sse,
		rdb:      deps.Redis,
		logger:   logger,
		simNowFn: time.Now,
		hitSem:   make(chan struct{}, 8),
	}
}

// Handler returns the HTTP handler with middleware (CORS, panic recovery).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleRoot)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /v1/status", s.handleHealthz)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	mux.HandleFunc("POST /v1/agent/infer", s.handleInfer)
	mux.HandleFunc("POST /v1/tools/search_menu", s.handleSearchMenu)
	mux.HandleFunc("POST /v1/tools/check_dietary", s.handleCheckDietary)
	mux.HandleFunc("POST /v1/tools/reservations", s.handleCreateReservation)
	mux.HandleFunc("GET /v1/tools/reservations/availability", s.handleSlotAvailability)
	mux.HandleFunc("POST /v1/tools/reservations/cancel", s.handleCancelReservation)
	mux.HandleFunc("POST /v1/tools/reservations/modify", s.handleModifyReservation)
	mux.HandleFunc("POST /v1/tools/reservations/lookup", s.handleLookupReservations)
	mux.HandleFunc("POST /v1/tools/waitlist", s.handleJoinWaitlist)
	mux.HandleFunc("POST /v1/tools/waitlist/claim", s.handleClaimWaitlist)
	mux.HandleFunc("POST /v1/admin/corpus/invalidate", s.handleAdminInvalidate)
	mux.HandleFunc("POST /v1/demo/simulate", s.handleDemoSimulate)
	mux.HandleFunc("GET /v1/telemetry/stream", s.handleTelemetryStream)
	mux.HandleFunc("GET /v1/live/events", s.handleTelemetryStream)
	return s.withRecover(s.withSecurityHeaders(s.withCORS(mux)))
}

// WaitSimulators waits for any active simulator goroutines to exit cleanly (used in tests/shutdown).
func (s *Server) WaitSimulators() {
	s.simWG.Wait()
}

type inferRequest struct {
	Query        string `json:"query"`
	SessionID    string `json:"session_id"`
	AgentName    string `json:"agent_name"`
	IncludeTrace bool   `json:"include_trace"`
}

type ipProgressDTO struct {
	Current   int  `json:"current"`
	Threshold int  `json:"threshold"`
	Promoted  bool `json:"promoted"`
}

type inferResponse struct {
	RequestID          string          `json:"request_id"`
	ReplicaID          string          `json:"replica_id"`
	Answer             string          `json:"answer"`
	CacheTier          model.CacheTier `json:"cache_tier"`
	Provider           string          `json:"provider"`
	Degraded           bool            `json:"degraded"`
	CorpusVersion      int64           `json:"corpus_version"`
	TokensPrompt       int             `json:"tokens_prompt"`
	TokensCompletion   int             `json:"tokens_completion"`
	TokensSaved        int             `json:"tokens_saved"`
	LatencyMS          float64         `json:"latency_ms"`
	ClusterID          string          `json:"cluster_id,omitempty"`
	DietaryFacets      []string        `json:"dietary_facets"`
	DishIDs            []string        `json:"dish_ids"`
	DistinctIPProgress ipProgressDTO   `json:"distinct_ip_progress"`
	Citations          []string        `json:"citations"`
}

func (s *Server) handleInfer(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	reqID := "req_" + uuid.NewString()
	clientIP := admission.ExtractClientIP(r, s.cfg.TrustedProxyHops)
	clientHMAC := admission.HMACClientIP([]byte(s.cfg.IPHMACPepper), clientIP)
	corpusVer := s.l1.CorpusVersion()

	var req inferRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	query, err := admission.SanitizeQuery(req.Query)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}

	if err := admission.CheckPromptInjection(query); err != nil {
		s.respondRefusal(w, reqID, start, corpusVer, "I can only help with MasalaMesh Kitchen's menu, dietary accommodations, hours, and table reservations.")
		return
	}

	normalized, canonicalHash := admission.Canonicalize(query)
	facets, dishIDs := admission.ExtractSymbolicConstraints(query, s.corpus)

	// Tier 1A: L1 exact version-checked LRU lookup (0 Redis calls, 0 LLM tokens).
	if hit, ok := s.l1.LookupExact(canonicalHash); ok {
		s.recordAndRespondHit(w, r.Context(), reqID, start, corpusVer, hit, model.TierL1Exact, clientHMAC, false)
		return
	}

	// Tier 2: Single-round-trip Lua (Token Bucket + versioned L2 exact cache GET).
	degraded := false
	if s.gate != nil {
		allowed, retryOrRem, l2Hit, gateErr := s.gate.AllowAndLookupL2(r.Context(), clientHMAC, corpusVer, canonicalHash)
		if gateErr != nil {
			degraded = true
			s.logger.Warn("redis gate unavailable; failing open", "request_id", reqID, "err", gateErr)
		} else if !allowed {
			retrySec := (retryOrRem + 999) / 1000
			if retrySec < 1 {
				retrySec = 1
			}
			w.Header().Set("Retry-After", fmt.Sprintf("%d", retrySec))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error":   admission.ErrRateLimited.Error(),
				"message": fmt.Sprintf("Too many requests; retry in %ds.", retrySec),
			})
			return
		} else if l2Hit != nil {
			s.l1.Put(*l2Hit)
			s.recordAndRespondHit(w, r.Context(), reqID, start, corpusVer, l2Hit, model.TierL2Redis, clientHMAC, degraded)
			return
		}
	}

	// Tier 1B: L1 dietary/allergen-safe semantic cosine scan (>=0.96 + exact facets & dish_ids).
	var queryVec []float32
	if s.embedder != nil {
		if v, embErr := s.embedder.Embed(r.Context(), query); embErr == nil {
			queryVec = v
			if semHit, _, ok, blocked := s.l1.LookupSemantic(queryVec, facets, dishIDs); blocked || ok {
				if blocked {
					s.metrics.IncSemanticGuardBlock()
				}
				if ok && semHit != nil {
					s.recordAndRespondHit(w, r.Context(), reqID, start, corpusVer, semHit, model.TierL1Semantic, clientHMAC, degraded)
					return
				}
			}
		} else {
			degraded = true
		}
	}

	// Tier 3: Coalesced RAG + Off-Topic Gate + LLM Failover.
	type missOutcome struct {
		refusal bool
		resp    llm.GenerationResponse
		entry   model.FAQEntry
		deg     bool
	}
	rawOut, shared, err := s.coal.Do(r.Context(), corpusVer, canonicalHash, func(execCtx context.Context) (any, error) {
		retRes, retErr := s.ret.Retrieve(execCtx, query, queryVec)
		if errors.Is(retErr, rag.ErrOffTopicRefusal) {
			return missOutcome{refusal: true, deg: retRes.Degraded}, nil
		}
		if retErr != nil {
			return nil, retErr
		}
		gen := s.router.Generate(execCtx, query, retRes.Chunks)
		clusterID := "cl_" + canonicalHash[:16]
		entry := model.FAQEntry{
			ClusterID:      clusterID,
			CanonicalHash:  canonicalHash,
			CanonicalQuery: query,
			NormalizedText: normalized,
			Answer:         gen.Answer,
			DietaryFacets:  facets,
			DishIDs:        dishIDs,
			SourceChunkIDs: gen.Citations,
			CorpusVersion:  corpusVer,
			Embedding:      queryVec,
		}
		return missOutcome{resp: gen, entry: entry, deg: retRes.Degraded || gen.Degraded}, nil
	})
	if err != nil {
		s.logger.Error("inference pipeline error", "request_id", reqID, "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error":   "ErrUpstreamUnavailable",
			"message": "Service temporarily unavailable; please retry.",
		})
		return
	}
	if shared {
		s.metrics.IncSingleflightShared()
	}

	outcome := rawOut.(missOutcome)
	if outcome.refusal {
		s.respondRefusal(w, reqID, start, corpusVer, "I'm MasalaMesh Kitchen's restaurant concierge! Ask me about our dishes, spice levels, allergens, Jain/halal options, hours, or table reservations.")
		return
	}

	degraded = degraded || outcome.deg
	prog := promotion.Progress{Threshold: s.cfg.PromotionThreshold}

	// Track distinct salted IPs ONLY for grounded, promotable answers.
	if outcome.resp.Promotable && s.tracker != nil && len(outcome.entry.SourceChunkIDs) > 0 {
		p, trackErr := s.tracker.Record(r.Context(), promotion.RecordOptions{
			ClientHMAC:    clientHMAC,
			ClusterID:     outcome.entry.ClusterID,
			CanonicalHash: canonicalHash,
			CorpusVersion: corpusVer,
			Threshold:     s.cfg.PromotionThreshold,
			Candidate:     outcome.entry,
		})
		if trackErr == nil {
			prog = p
			if p.JustEnqueued {
				s.metrics.IncPromotions()
			}
		} else {
			degraded = true
			s.logger.Warn("promotion tracking failed", "request_id", reqID, "err", trackErr)
		}
	}

	latMS := elapsedMS(start)
	s.metrics.RecordRequest(outcome.resp.CacheTier, latMS, 0)
	s.sse.Broadcast(model.TelemetryEvent{
		TS:                  time.Now().UTC().Format(time.RFC3339),
		ReplicaID:           s.cfg.ReplicaID,
		Type:                "INFER_MISS",
		CacheTier:           outcome.resp.CacheTier,
		QueryLabel:          truncateLabel(query),
		LatencyMS:           latMS,
		TokensSaved:         0,
		DistinctIPCurrent:   prog.Current,
		DistinctIPThreshold: prog.Threshold,
		Promoted:            prog.Promoted,
		Simulated:           false,
	})

	writeJSON(w, http.StatusOK, inferResponse{
		RequestID:        reqID,
		ReplicaID:        s.cfg.ReplicaID,
		Answer:           outcome.resp.Answer,
		CacheTier:        outcome.resp.CacheTier,
		Provider:         outcome.resp.Provider,
		Degraded:         degraded,
		CorpusVersion:    corpusVer,
		TokensPrompt:     outcome.resp.TokensPrompt,
		TokensCompletion: outcome.resp.TokensCompletion,
		TokensSaved:      0,
		LatencyMS:        latMS,
		ClusterID:        outcome.entry.ClusterID,
		DietaryFacets:    nonNil(facets),
		DishIDs:          nonNil(dishIDs),
		DistinctIPProgress: ipProgressDTO{
			Current:   prog.Current,
			Threshold: prog.Threshold,
			Promoted:  prog.Promoted,
		},
		Citations: nonNil(outcome.resp.Citations),
	})
}

func (s *Server) recordAndRespondHit(
	w http.ResponseWriter,
	ctx context.Context,
	reqID string,
	start time.Time,
	corpusVer int64,
	hit *model.FAQEntry,
	tier model.CacheTier,
	clientHMAC string,
	degraded bool,
) {
	prog := promotion.Progress{
		Current:   hit.DistinctIPCount,
		Threshold: s.cfg.PromotionThreshold,
		Promoted:  hit.Promoted,
	}
	if s.tracker != nil && !hit.Promoted {
		if p, err := s.tracker.Record(ctx, promotion.RecordOptions{
			ClientHMAC:    clientHMAC,
			ClusterID:     hit.ClusterID,
			CanonicalHash: hit.CanonicalHash,
			CorpusVersion: corpusVer,
			Threshold:     s.cfg.PromotionThreshold,
			Candidate:     *hit,
		}); err == nil {
			prog = p
		}
	}
	if s.faqStore != nil && hit.Promoted {
		select {
		case s.hitSem <- struct{}{}:
			go func(id string) {
				defer func() { <-s.hitSem }()
				hCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = s.faqStore.IncrementHitCount(hCtx, id)
			}(hit.ClusterID)
		default:
			// Drop non-critical analytics increment under saturation instead of piling goroutines.
		}
	}

	latMS := elapsedMS(start)
	s.metrics.RecordRequest(tier, latMS, EstimatedSavedToks)
	s.sse.Broadcast(model.TelemetryEvent{
		TS:                  time.Now().UTC().Format(time.RFC3339),
		ReplicaID:           s.cfg.ReplicaID,
		Type:                "CACHE_HIT",
		CacheTier:           tier,
		QueryLabel:          truncateLabel(hit.CanonicalQuery),
		LatencyMS:           latMS,
		TokensSaved:         EstimatedSavedToks,
		DistinctIPCurrent:   prog.Current,
		DistinctIPThreshold: prog.Threshold,
		Promoted:            prog.Promoted,
		Simulated:           false,
	})

	writeJSON(w, http.StatusOK, inferResponse{
		RequestID:     reqID,
		ReplicaID:     s.cfg.ReplicaID,
		Answer:        hit.Answer,
		CacheTier:     tier,
		Provider:      "cache",
		Degraded:      degraded,
		CorpusVersion: corpusVer,
		TokensSaved:   EstimatedSavedToks,
		LatencyMS:     latMS,
		ClusterID:     hit.ClusterID,
		DietaryFacets: nonNil(hit.DietaryFacets),
		DishIDs:       nonNil(hit.DishIDs),
		DistinctIPProgress: ipProgressDTO{
			Current:   prog.Current,
			Threshold: prog.Threshold,
			Promoted:  prog.Promoted,
		},
		Citations: nonNil(hit.SourceChunkIDs),
	})
}

func (s *Server) respondRefusal(w http.ResponseWriter, reqID string, start time.Time, corpusVer int64, msg string) {
	latMS := elapsedMS(start)
	s.metrics.RecordRequest(model.TierGuardrailRefusal, latMS, EstimatedSavedToks)
	s.sse.Broadcast(model.TelemetryEvent{
		TS:                  time.Now().UTC().Format(time.RFC3339),
		ReplicaID:           s.cfg.ReplicaID,
		Type:                "GUARDRAIL_REFUSAL",
		CacheTier:           model.TierGuardrailRefusal,
		LatencyMS:           latMS,
		TokensSaved:         EstimatedSavedToks,
		DistinctIPThreshold: s.cfg.PromotionThreshold,
	})
	writeJSON(w, http.StatusOK, inferResponse{
		RequestID:     reqID,
		ReplicaID:     s.cfg.ReplicaID,
		Answer:        msg,
		CacheTier:     model.TierGuardrailRefusal,
		Provider:      "guardrail",
		CorpusVersion: corpusVer,
		TokensSaved:   EstimatedSavedToks,
		LatencyMS:     latMS,
		DietaryFacets: []string{},
		DishIDs:       []string{},
		DistinctIPProgress: ipProgressDTO{
			Current:   0,
			Threshold: s.cfg.PromotionThreshold,
			Promoted:  false,
		},
		Citations: []string{},
	})
}

func (s *Server) handleSearchMenu(w http.ResponseWriter, r *http.Request) {
	var req webmcp.SearchMenuRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, webmcp.SearchMenu(s.corpus, req))
}

func (s *Server) handleCheckDietary(w http.ResponseWriter, r *http.Request) {
	var req webmcp.CheckDietaryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, webmcp.CheckDietary(s.corpus, req))
}

func (s *Server) writeReservationErr(w http.ResponseWriter, err error) {
	var slotFull *model.SlotFullError
	switch {
	case errors.As(err, &slotFull):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":           "ErrSlotFull",
			"slot_full":       true,
			"message":         slotFull.Error(),
			"capacity":        slotFull.Capacity,
			"booked_seats":    slotFull.BookedSeats,
			"available_seats": slotFull.AvailableSeats,
		})
	case errors.Is(err, admission.ErrInvalidRequest):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
	case errors.Is(err, model.ErrPhoneMismatch):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": model.ErrPhoneMismatch.Error(), "message": "phone number does not match that verification code"})
	case errors.Is(err, model.ErrReservationNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": model.ErrReservationNotFound.Error(), "message": "no matching reservation or waitlist entry found"})
	case errors.Is(err, model.ErrWaitlistNotReady):
		writeJSON(w, http.StatusConflict, map[string]string{"error": model.ErrWaitlistNotReady.Error(), "message": "this waitlist entry has not been notified of an open table yet"})
	default:
		s.logger.Error("reservation operation failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ErrReservationUnavailable", "message": "Unable to complete reservation request."})
	}
}

func (s *Server) handleCreateReservation(w http.ResponseWriter, r *http.Request) {
	var req webmcp.CreateReservationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	idempKey := r.Header.Get("Idempotency-Key")
	res, err := webmcp.CreateReservation(r.Context(), s.resStore, idempKey, req, s.cfg.SlotMaxCapacity)
	if err != nil {
		s.writeReservationErr(w, err)
		return
	}
	status := http.StatusCreated
	if res.Replayed {
		status = http.StatusOK
	}
	writeJSON(w, status, res)
}

func (s *Server) handleSlotAvailability(w http.ResponseWriter, r *http.Request) {
	slotTS := r.URL.Query().Get("slot_ts")
	avail, err := webmcp.GetSlotAvailability(r.Context(), s.resStore, slotTS, s.cfg.SlotMaxCapacity)
	if err != nil {
		s.writeReservationErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, avail)
}

func (s *Server) handleCancelReservation(w http.ResponseWriter, r *http.Request) {
	var req webmcp.CancelReservationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	cancelled, promoted, notifs, err := webmcp.CancelReservation(r.Context(), s.resStore, req, s.cfg.SlotMaxCapacity)
	if err != nil {
		s.writeReservationErr(w, err)
		return
	}
	s.notifyWaitlistPromotions(promoted, notifs)
	writeJSON(w, http.StatusOK, map[string]any{
		"reservation":       cancelled,
		"promoted_waitlist": promoted,
		"notifications":     notifs,
	})
}

func (s *Server) handleModifyReservation(w http.ResponseWriter, r *http.Request) {
	var req webmcp.ModifyReservationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	updated, promoted, notifs, err := webmcp.ModifyReservation(r.Context(), s.resStore, req, s.cfg.SlotMaxCapacity)
	if err != nil {
		s.writeReservationErr(w, err)
		return
	}
	s.notifyWaitlistPromotions(promoted, notifs)
	writeJSON(w, http.StatusOK, map[string]any{
		"reservation":       updated,
		"promoted_waitlist": promoted,
		"notifications":     notifs,
	})
}

func (s *Server) handleJoinWaitlist(w http.ResponseWriter, r *http.Request) {
	var req webmcp.JoinWaitlistRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	entry, notif, err := webmcp.JoinWaitlist(r.Context(), s.resStore, req)
	if err != nil {
		s.writeReservationErr(w, err)
		return
	}
	s.maybeSendTwilioSMS(notif)
	writeJSON(w, http.StatusCreated, map[string]any{
		"waitlist_entry": entry,
		"notification":   notif,
	})
}

func (s *Server) handleClaimWaitlist(w http.ResponseWriter, r *http.Request) {
	var req webmcp.ClaimWaitlistRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	res, notif, err := webmcp.ClaimWaitlist(r.Context(), s.resStore, req, s.cfg.SlotMaxCapacity)
	if err != nil {
		s.writeReservationErr(w, err)
		return
	}
	s.maybeSendTwilioSMS(notif)
	writeJSON(w, http.StatusCreated, map[string]any{
		"reservation":  res,
		"notification": notif,
	})
}

func (s *Server) handleLookupReservations(w http.ResponseWriter, r *http.Request) {
	var req webmcp.LookupReservationsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	resList, wlList, smsList, err := webmcp.LookupReservations(r.Context(), s.resStore, req)
	if err != nil {
		s.writeReservationErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reservations":  resList,
		"waitlist":      wlList,
		"notifications": smsList,
	})
}

func (s *Server) handleAdminInvalidate(w http.ResponseWriter, r *http.Request) {
	provided := r.Header.Get("X-Admin-Token")
	if s.cfg.AdminToken == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(s.cfg.AdminToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "ErrUnauthorized", "message": "invalid admin token"})
		return
	}
	prev, next, invalidated, err := s.faqStore.BumpCorpusVersion(r.Context())
	if err != nil {
		s.logger.Error("corpus invalidate failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "ErrInvalidateFailed", "message": "failed to bump corpus version"})
		return
	}
	s.l1.SetCorpusVersion(next)
	if s.gate != nil {
		_ = s.gate.PublishCacheEvent(r.Context(), fmt.Sprintf("EVICT:%d", next))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"previous_version":  prev,
		"corpus_version":    next,
		"invalidated_faqs":  invalidated,
		"broadcast_channel": cache.CacheEventsChannel,
	})
}

func (s *Server) handleTelemetryStream(w http.ResponseWriter, r *http.Request) {
	clientIP := admission.ExtractClientIP(r, s.cfg.TrustedProxyHops)
	clientHMAC := admission.HMACClientIP([]byte(s.cfg.IPHMACPepper), clientIP)
	s.sse.ServeStream(w, r, clientHMAC)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	redisStatus := "disabled"
	if s.gate != nil {
		if err := s.gate.Ping(r.Context()); err != nil {
			redisStatus = "error"
		} else {
			redisStatus = "ok"
		}
	}
	pgStatus := "memory"
	if pinger, ok := s.faqStore.(interface{ Ping(context.Context) error }); ok {
		if err := pinger.Ping(r.Context()); err != nil {
			pgStatus = "error"
		} else {
			pgStatus = "ok"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"replica_id":     s.cfg.ReplicaID,
		"corpus_version": s.l1.CorpusVersion(),
		"redis":          redisStatus,
		"postgres":       pgStatus,
		"l1_faqs":        s.l1.EntryCount(),
		"l1_vectors":     s.l1.VectorCount(),
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(s.metrics.PrometheusText()))
}

func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowOrigin := "*"
		if len(s.cfg.AllowedOrigins) > 0 && s.cfg.AllowedOrigins[0] != "*" {
			w.Header().Add("Vary", "Origin")
			allowOrigin = ""
			for _, allowed := range s.cfg.AllowedOrigins {
				if origin == allowed {
					allowOrigin = origin
					break
				}
			}
		}
		if allowOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key, X-Admin-Token")
		w.Header().Set("Access-Control-Expose-Headers", "Retry-After")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("http handler panic recovered", "path", r.URL.Path, "panic", rec)
				writeJSON(w, http.StatusInternalServerError, map[string]string{
					"error":   "ErrInternalServer",
					"message": "unexpected internal error",
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func (s *Server) handleRoot(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service":     "MasalaMesh API Gateway",
		"status":      "ok",
		"replica_id":  s.cfg.ReplicaID,
		"flagship_ui": "https://masalamesh.onrender.com",
		"peer_agent":  "https://masalamesh-peer.onrender.com",
		"endpoints": map[string]string{
			"status":       "GET /v1/status",
			"healthz":      "GET /healthz",
			"infer":        "POST /v1/agent/infer",
			"reservations": "POST /v1/tools/reservations",
			"live_events":  "GET /v1/live/events",
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func elapsedMS(start time.Time) float64 {
	ms := float64(time.Since(start).Microseconds()) / 1000.0
	if ms < 0.01 {
		return 0.01
	}
	return ms
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func truncateLabel(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 48 {
		return s[:45] + "..."
	}
	return s
}
