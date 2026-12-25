package promotion

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/scripts/lua"
)

const (
	DefaultStreamName   = "promo:stream"
	DefaultStreamMaxLen = 10000
	DefaultSetCap       = 31
	DefaultProdTTL      = 24 * time.Hour
	DefaultSimTTL       = 5 * time.Minute
)

// Progress reports the atomic result of distinct_ip_promote.lua.
type Progress struct {
	Current      int  `json:"current"`
	Threshold    int  `json:"threshold"`
	Promoted     bool `json:"promoted"`
	JustEnqueued bool `json:"just_enqueued"`
}

// RecordOptions specifies a promotion tracking call.
// NamespacePrefix is "" for production and "sim:" for the isolated demo simulator.
type RecordOptions struct {
	NamespacePrefix string
	ClientHMAC      string
	ClusterID       string
	CanonicalHash   string
	CorpusVersion   int64
	Threshold       int
	Cap             int
	TTL             time.Duration
	Candidate       model.FAQEntry
}

// Tracker runs distinct_ip_promote.lua atomically against Redis.
type Tracker struct {
	rdb       redis.UniversalClient
	script    *redis.Script
	threshold int
	setCap    int
	maxLen    int
}

// NewTracker constructs a Tracker with the embedded distinct_ip_promote.lua script.
func NewTracker(rdb redis.UniversalClient, threshold int) *Tracker {
	if threshold < 1 {
		threshold = 30
	}
	capVal := threshold + 1
	if capVal < 2 {
		capVal = 2
	}
	return &Tracker{
		rdb:       rdb,
		script:    redis.NewScript(lua.DistinctIPPromoteScript),
		threshold: threshold,
		setCap:    capVal,
		maxLen:    DefaultStreamMaxLen,
	}
}

// Record tracks one distinct salted client HMAC and atomically enqueues a durable
// Redis Stream event when SCARD reaches threshold.
func (t *Tracker) Record(ctx context.Context, opts RecordOptions) (Progress, error) {
	threshold := opts.Threshold
	if threshold < 1 {
		threshold = t.threshold
	}
	capVal := opts.Cap
	if capVal < threshold {
		capVal = threshold + 1
	}
	ttl := opts.TTL
	if ttl <= 0 {
		if opts.NamespacePrefix != "" {
			ttl = DefaultSimTTL
		} else {
			ttl = DefaultProdTTL
		}
	}
	if t.rdb == nil {
		return Progress{Current: 0, Threshold: threshold}, fmt.Errorf("promotion: redis client is nil")
	}
	if opts.ClientHMAC == "" || opts.ClusterID == "" || opts.CanonicalHash == "" {
		return Progress{Threshold: threshold}, fmt.Errorf("promotion: missing required tracking identifiers")
	}

	saltHex, err := randomSaltHex(16)
	if err != nil {
		return Progress{Threshold: threshold}, fmt.Errorf("promotion: generate salt: %w", err)
	}

	candidate := opts.Candidate
	candidate.ClusterID = opts.ClusterID
	candidate.CanonicalHash = opts.CanonicalHash
	candidate.CorpusVersion = opts.CorpusVersion
	payloadBytes, err := json.Marshal(candidate)
	if err != nil {
		return Progress{Threshold: threshold}, fmt.Errorf("promotion: marshal candidate: %w", err)
	}

	prefix := opts.NamespacePrefix
	// Version-scope the tracking keys: after a corpus invalidation the same question must be able to
	// re-earn promotion instead of being blocked by the old version's queued:q flag (24h TTL).
	keyID := fmt.Sprintf("%s:v%d", opts.ClusterID, opts.CorpusVersion)
	keys := []string{
		prefix + "salt:q:" + keyID,
		prefix + "ipset:q:" + keyID,
		prefix + "queued:q:" + keyID,
		prefix + DefaultStreamName,
	}

	res, err := t.script.Run(
		ctx,
		t.rdb,
		keys,
		opts.ClientHMAC,
		int64(ttl.Seconds()),
		capVal,
		threshold,
		saltHex,
		opts.ClusterID,
		opts.CanonicalHash,
		strconv.FormatInt(opts.CorpusVersion, 10),
		t.maxLen,
		string(payloadBytes),
	).Slice()
	if err != nil {
		return Progress{Threshold: threshold}, fmt.Errorf("promotion: lua eval: %w", err)
	}
	if len(res) < 3 {
		return Progress{Threshold: threshold}, fmt.Errorf("promotion: unexpected lua reply length %d", len(res))
	}

	count, _ := toInt(res[0])
	queued, _ := toInt(res[1])
	justEnqueued, _ := toInt(res[2])
	return Progress{
		Current:      count,
		Threshold:    threshold,
		Promoted:     queued == 1,
		JustEnqueued: justEnqueued == 1,
	}, nil
}

func randomSaltHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int64:
		return int(n), true
	case int:
		return n, true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}
