package telemetry

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

// Metrics holds lock-free atomic counters exported in Prometheus format at GET /metrics.
type Metrics struct {
	tierCounts          map[model.CacheTier]*atomic.Int64
	tokensSavedTotal    atomic.Int64
	promotionsTotal     atomic.Int64
	semanticGuardBlocks atomic.Int64
	singleflightShared  atomic.Int64
	sseClientsActive    atomic.Int64
	sseDroppedEvents    atomic.Int64
	latencyBucketLT5    atomic.Int64
	latencyBucketLT50   atomic.Int64
	latencyBucketLT250  atomic.Int64
	latencyBucketLT1000 atomic.Int64
	latencyBucketInf    atomic.Int64
	latencyCount        atomic.Int64
	latencySumMSMicros  atomic.Int64
}

// NewMetrics initializes counters for every model.CacheTier enum value.
func NewMetrics() *Metrics {
	tiers := make(map[model.CacheTier]*atomic.Int64, len(model.AllCacheTiers))
	for _, t := range model.AllCacheTiers {
		tiers[t] = &atomic.Int64{}
	}
	return &Metrics{tierCounts: tiers}
}

func (m *Metrics) RecordRequest(tier model.CacheTier, latencyMS float64, tokensSaved int) {
	if c, ok := m.tierCounts[tier]; ok {
		c.Add(1)
	}
	if tokensSaved > 0 {
		m.tokensSavedTotal.Add(int64(tokensSaved))
	}
	m.latencyCount.Add(1)
	m.latencySumMSMicros.Add(int64(latencyMS * 1000))
	switch {
	case latencyMS <= 5:
		m.latencyBucketLT5.Add(1)
	case latencyMS <= 50:
		m.latencyBucketLT50.Add(1)
	case latencyMS <= 250:
		m.latencyBucketLT250.Add(1)
	case latencyMS <= 1000:
		m.latencyBucketLT1000.Add(1)
	}
	m.latencyBucketInf.Add(1)
}

func (m *Metrics) IncPromotions()         { m.promotionsTotal.Add(1) }
func (m *Metrics) IncSemanticGuardBlock() { m.semanticGuardBlocks.Add(1) }
func (m *Metrics) IncSingleflightShared() { m.singleflightShared.Add(1) }
func (m *Metrics) SetSSEClients(n int64)  { m.sseClientsActive.Store(n) }
func (m *Metrics) IncSSEDropped()         { m.sseDroppedEvents.Add(1) }

// PrometheusText formats all metrics in standard Prometheus exposition text format.
func (m *Metrics) PrometheusText() string {
	var b strings.Builder
	b.WriteString("# HELP masalamesh_requests_total Total inference requests by cache tier.\n")
	b.WriteString("# TYPE masalamesh_requests_total counter\n")
	for _, tier := range model.AllCacheTiers {
		fmt.Fprintf(&b, "masalamesh_requests_total{tier=%q} %d\n", tier, m.tierCounts[tier].Load())
	}
	fmt.Fprintf(&b, "# TYPE masalamesh_tokens_saved_total counter\nmasalamesh_tokens_saved_total %d\n", m.tokensSavedTotal.Load())
	fmt.Fprintf(&b, "# TYPE masalamesh_promotions_total counter\nmasalamesh_promotions_total %d\n", m.promotionsTotal.Load())
	fmt.Fprintf(&b, "# TYPE masalamesh_semantic_guard_blocks_total counter\nmasalamesh_semantic_guard_blocks_total %d\n", m.semanticGuardBlocks.Load())
	fmt.Fprintf(&b, "# TYPE masalamesh_singleflight_coalesced_total counter\nmasalamesh_singleflight_coalesced_total %d\n", m.singleflightShared.Load())
	fmt.Fprintf(&b, "# TYPE masalamesh_sse_clients gauge\nmasalamesh_sse_clients %d\n", m.sseClientsActive.Load())
	fmt.Fprintf(&b, "# TYPE masalamesh_sse_dropped_events_total counter\nmasalamesh_sse_dropped_events_total %d\n", m.sseDroppedEvents.Load())

	b.WriteString("# TYPE masalamesh_latency_ms histogram\n")
	b5 := m.latencyBucketLT5.Load()
	b50 := b5 + m.latencyBucketLT50.Load()
	b250 := b50 + m.latencyBucketLT250.Load()
	b1000 := b250 + m.latencyBucketLT1000.Load()
	bInf := m.latencyBucketInf.Load()
	fmt.Fprintf(&b, "masalamesh_latency_ms_bucket{le=\"5\"} %d\n", b5)
	fmt.Fprintf(&b, "masalamesh_latency_ms_bucket{le=\"50\"} %d\n", b50)
	fmt.Fprintf(&b, "masalamesh_latency_ms_bucket{le=\"250\"} %d\n", b250)
	fmt.Fprintf(&b, "masalamesh_latency_ms_bucket{le=\"1000\"} %d\n", b1000)
	fmt.Fprintf(&b, "masalamesh_latency_ms_bucket{le=\"+Inf\"} %d\n", bInf)
	fmt.Fprintf(&b, "masalamesh_latency_ms_sum %.3f\n", float64(m.latencySumMSMicros.Load())/1000.0)
	fmt.Fprintf(&b, "masalamesh_latency_ms_count %d\n", m.latencyCount.Load())
	return b.String()
}
