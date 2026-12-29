package api

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/prabhsharan1/masalamesh/backend/internal/admission"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/internal/promotion"
)

type simulateRequest struct {
	PromptID     string `json:"prompt_id"`
	SyntheticIPs int    `json:"synthetic_ips"`
}

// handleDemoSimulate fires a bounded synthetic multi-IP burst strictly against
// a server-side allowlist of 4 vetted prompts inside the isolated "sim:" Redis
// namespace. Protected by a global mutex and cooldown so it can never poison
// production promoted_faqs or exhaust LLM quotas.
func (s *Server) handleDemoSimulate(w http.ResponseWriter, r *http.Request) {
	var req simulateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": admission.ErrInvalidRequest.Error(), "message": err.Error()})
		return
	}
	sp, ok := s.corpus.SimulatorByID[req.PromptID]
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   admission.ErrInvalidRequest.Error(),
			"message": "prompt_id must match one of the 4 server-allowlisted simulator prompts",
		})
		return
	}

	syntheticIPs := req.SyntheticIPs
	if syntheticIPs == 0 {
		syntheticIPs = 35
	}
	if syntheticIPs < 5 {
		syntheticIPs = 5
	}
	if syntheticIPs > 40 {
		syntheticIPs = 40
	}

	now := s.simNowFn()
	s.simMu.Lock()
	if s.simRunning {
		s.simMu.Unlock()
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error":   "ErrSimulatorBusy",
			"message": "A simulation burst is already running.",
		})
		return
	}
	cooldown := time.Duration(s.cfg.SimCooldownSec) * time.Second
	if !s.simLastRun.IsZero() && cooldown > 0 && now.Sub(s.simLastRun) < cooldown {
		rem := int((cooldown - now.Sub(s.simLastRun)).Seconds()) + 1
		s.simMu.Unlock()
		w.Header().Set("Retry-After", fmt.Sprintf("%d", rem))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error":   "ErrSimulatorCooldown",
			"message": fmt.Sprintf("Simulator cooling down; retry in %ds.", rem),
		})
		return
	}
	s.simRunning = true
	s.simLastRun = now
	s.simMu.Unlock()

	runID := "sim_run_" + uuid.NewString()[:8]
	corpusVer := s.l1.CorpusVersion()

	s.simWG.Add(1)
	go func() {
		defer s.simWG.Done()
		defer func() {
			s.simMu.Lock()
			s.simRunning = false
			s.simMu.Unlock()
		}()
		s.runSimulationBurst(runID, sp.PromptID, sp.Query, syntheticIPs, corpusVer)
	}()

	writeJSON(w, http.StatusAccepted, map[string]any{
		"run_id":             runID,
		"prompt_id":          sp.PromptID,
		"query":              sp.Query,
		"synthetic_ips":      syntheticIPs,
		"isolated_namespace": "sim:",
		"stream_hint":        "/v1/telemetry/stream",
	})
}

func (s *Server) runSimulationBurst(runID, promptID, query string, syntheticIPs int, corpusVer int64) {
	_, canonicalHash := admission.Canonicalize(query)
	clusterID := fmt.Sprintf("sim_%s_%s_%s", runID, promptID, canonicalHash[:8])
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	// Keep concurrency modest so Upstash Free Tier TLS connections do not spike or drop frames.
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i := 1; i <= syntheticIPs; i++ {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int) {
			defer wg.Done()
			defer func() { <-sem }()

			fakeIP := fmt.Sprintf("198.51.100.%d", idx)
			fakeHMAC := admission.HMACClientIP([]byte(s.cfg.IPHMACPepper), runID+":"+fakeIP)

			prog := promotion.Progress{
				Current:   idx,
				Threshold: s.cfg.PromotionThreshold,
				Promoted:  idx >= s.cfg.PromotionThreshold,
			}
			if s.tracker != nil {
				opts := promotion.RecordOptions{
					NamespacePrefix: "sim:",
					ClientHMAC:      fakeHMAC,
					ClusterID:       clusterID,
					CanonicalHash:   canonicalHash,
					CorpusVersion:   corpusVer,
					Threshold:       s.cfg.PromotionThreshold,
					TTL:             promotion.DefaultSimTTL,
					Candidate: model.FAQEntry{
						ClusterID:      clusterID,
						CanonicalHash:  canonicalHash,
						CanonicalQuery: query,
						SourceChunkIDs: []string{"sim:" + promptID},
						CorpusVersion:  corpusVer,
						Answer:         "[Simulated isolated promotion demo]",
					},
				}
				var p promotion.Progress
				var err error
				for attempt := 0; attempt < 3; attempt++ {
					p, err = s.tracker.Record(ctx, opts)
					if err == nil {
						break
					}
					if attempt < 2 {
						select {
						case <-ctx.Done():
							return
						case <-time.After(150 * time.Millisecond):
						}
					}
				}
				if err != nil {
					s.logger.Warn("simulator lua record failed", "run_id", runID, "err", err)
					return
				}
				prog = p
			}

			evType := "SIM_IP_TRACKED"
			tier := model.TierLLMLive
			latMS := 120.0
			toksSaved := 0
			if prog.Promoted && !prog.JustEnqueued {
				evType = "SIM_CACHE_HIT"
				tier = model.TierL1Exact
				latMS = 1.4
				toksSaved = EstimatedSavedToks
			} else if prog.JustEnqueued {
				evType = "SIM_PROMOTED"
			}

			s.sse.Broadcast(model.TelemetryEvent{
				TS:                  time.Now().UTC().Format(time.RFC3339),
				ReplicaID:           s.cfg.ReplicaID,
				Type:                evType,
				CacheTier:           tier,
				QueryLabel:          truncateLabel(query),
				LatencyMS:           latMS,
				TokensSaved:         toksSaved,
				DistinctIPCurrent:   prog.Current,
				DistinctIPThreshold: prog.Threshold,
				Promoted:            prog.Promoted,
				Simulated:           true,
			})
			if prog.Current%5 == 0 || prog.JustEnqueued || prog.Promoted {
				s.sse.FlushProxyBuffer()
			}
		}(i)
	}
	wg.Wait()
	s.sse.FlushProxyBuffer()
}
