package telemetry

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

const (
	SubscriberBufferSize = 128
	KeepaliveInterval    = 10 * time.Second
)

// ErrSSELimitExceeded indicates global or per-IP concurrent SSE stream limits were hit.
var ErrSSELimitExceeded = errors.New("ErrSSELimitExceeded")

// proxyFlushFrame is an 8 KB standard SSE comment (ignored by EventSource) that
// pushes events through reverse-proxy chunk buffers (such as Render static rewrites).
var proxyFlushFrame = []byte(":" + strings.Repeat(" ", 8192) + "\n\n")

type subscriber struct {
	ipHMAC string
	ch     chan []byte
}

// SSEHub manages on-demand Server-Sent Events streams with strict global and
// per-IP caps so open tabs cannot exhaust Render's 512 MB RAM budget.
type SSEHub struct {
	mu        sync.Mutex
	globalCap int
	perIPCap  int
	clients   map[*subscriber]struct{}
	perIP     map[string]int
	metrics   *Metrics
	keepalive time.Duration
}

// NewSSEHub creates a bounded SSE hub.
func NewSSEHub(globalCap, perIPCap int, metrics *Metrics) *SSEHub {
	if globalCap < 1 {
		globalCap = 50
	}
	if perIPCap < 1 {
		perIPCap = 2
	}
	return &SSEHub{
		globalCap: globalCap,
		perIPCap:  perIPCap,
		clients:   make(map[*subscriber]struct{}),
		perIP:     make(map[string]int),
		metrics:   metrics,
		keepalive: KeepaliveInterval,
	}
}

// Subscribe registers a new stream subscriber or returns ErrSSELimitExceeded.
func (h *SSEHub) Subscribe(ipHMAC string) (<-chan []byte, func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) >= h.globalCap || h.perIP[ipHMAC] >= h.perIPCap {
		return nil, nil, ErrSSELimitExceeded
	}
	sub := &subscriber{
		ipHMAC: ipHMAC,
		ch:     make(chan []byte, SubscriberBufferSize),
	}
	h.clients[sub] = struct{}{}
	h.perIP[ipHMAC]++
	if h.metrics != nil {
		h.metrics.SetSSEClients(int64(len(h.clients)))
	}

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if _, ok := h.clients[sub]; ok {
				delete(h.clients, sub)
				close(sub.ch)
				h.perIP[ipHMAC]--
				if h.perIP[ipHMAC] <= 0 {
					delete(h.perIP, ipHMAC)
				}
				if h.metrics != nil {
					h.metrics.SetSSEClients(int64(len(h.clients)))
				}
			}
		})
	}
	return sub.ch, unsub, nil
}

// Broadcast publishes a telemetry event non-blockingly to all connected subscribers.
// Slow subscribers drop oldest-by-skip without blocking hot inference paths.
func (h *SSEHub) Broadcast(ev model.TelemetryEvent) {
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: telemetry\ndata: %s\n\n", data))
	h.broadcastFrame(frame)
}

// FlushProxyBuffer sends an 8 KB SSE comment frame so buffering proxies flush queued events.
func (h *SSEHub) FlushProxyBuffer() {
	h.broadcastFrame(proxyFlushFrame)
}

func (h *SSEHub) broadcastFrame(frame []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.clients {
		select {
		case sub.ch <- frame:
		default:
			if h.metrics != nil {
				h.metrics.IncSSEDropped()
			}
		}
	}
}

// ServeStream handles GET /v1/telemetry/stream with unbuffered headers and keepalives.
func (h *SSEHub) ServeStream(w http.ResponseWriter, r *http.Request, ipHMAC string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	ch, unsub, err := h.Subscribe(ipHMAC)
	if err != nil {
		http.Error(w, `{"error":"ErrSSELimitExceeded","message":"too many concurrent telemetry streams"}`, http.StatusTooManyRequests)
		return
	}
	defer unsub()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(":connected\n\n"))
	_, _ = w.Write(proxyFlushFrame)
	flusher.Flush()

	ticker := time.NewTicker(h.keepalive)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case frame, ok := <-ch:
			if !ok {
				return
			}
			if _, err := w.Write(frame); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := w.Write([]byte(":keepalive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// ActiveCount returns the current number of active SSE subscribers.
func (h *SSEHub) ActiveCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}
