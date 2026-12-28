package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultDevPepper = "dev-pepper-change-in-prod"
	DefaultDevAdmin  = "dev-admin-token-change-in-prod"
)

// Config holds runtime configuration for the MasalaMesh Go gateway.
type Config struct {
	Port               string
	ReplicaID          string
	DatabaseURL        string
	RedisURL           string
	IPHMACPepper       string
	UsingDefaultPepper bool
	AdminToken         string
	TrustedProxyHops   int
	CorpusPath         string

	LLMBaseURL       string
	GroqAPIKey       string
	GroqModel        string
	GeminiAPIKey     string
	GeminiModel      string
	GeminiEmbedModel string
	EmbedBaseURL     string
	EmbedAPIKey      string
	EmbedModel       string

	PromotionThreshold int
	SlotMaxCapacity    int
	RateLimitCap       float64
	RateLimitRefill    float64
	SSEGlobalCap       int
	SSEPerIPCap        int
	SimCooldownSec     int
	AllowedOrigins     []string

	// Optional Twilio SMS delivery (when all 3 are set, SMS notifications also dispatch live).
	TwilioAccountSID string
	TwilioAuthToken  string
	TwilioFromNumber string
}

// Load reads environment variables, applies safe defaults, and validates bounds.
func Load() (Config, error) {
	pepper := envOr("IP_HMAC_PEPPER", DefaultDevPepper)
	cfg := Config{
		Port:               envOr("PORT", "8080"),
		ReplicaID:          envOr("REPLICA_ID", "api-local"),
		DatabaseURL:        strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RedisURL:           strings.TrimSpace(os.Getenv("REDIS_URL")),
		IPHMACPepper:       pepper,
		UsingDefaultPepper: pepper == DefaultDevPepper,
		AdminToken:         envOr("ADMIN_TOKEN", DefaultDevAdmin),
		TrustedProxyHops:   envInt("TRUSTED_PROXY_HOPS", 1),
		CorpusPath:         strings.TrimSpace(os.Getenv("CORPUS_PATH")),

		LLMBaseURL:       strings.TrimSpace(os.Getenv("LLM_BASE_URL")),
		GroqAPIKey:       strings.TrimSpace(os.Getenv("GROQ_API_KEY")),
		GroqModel:        envOr("GROQ_MODEL", "llama-3.1-8b-instant"),
		GeminiAPIKey:     strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiModel:      envOr("GEMINI_MODEL", "gemini-2.0-flash"),
		GeminiEmbedModel: envOr("GEMINI_EMBED_MODEL", "text-embedding-004"),
		EmbedBaseURL:     strings.TrimSpace(os.Getenv("EMBED_BASE_URL")),
		EmbedAPIKey:      strings.TrimSpace(os.Getenv("EMBED_API_KEY")),
		EmbedModel:       envOr("EMBED_MODEL", "BAAI/bge-small-en-v1.5"),

		PromotionThreshold: envInt("PROMOTION_THRESHOLD", 30),
		SlotMaxCapacity:    envInt("SLOT_MAX_CAPACITY", 12),
		RateLimitCap:       envFloat("RATE_LIMIT_CAP", 20),
		RateLimitRefill:    envFloat("RATE_LIMIT_REFILL", 1.0),
		SSEGlobalCap:       envInt("SSE_GLOBAL_CAP", 50),
		SSEPerIPCap:        envInt("SSE_PER_IP_CAP", 2),
		SimCooldownSec:     envInt("SIM_COOLDOWN_SEC", 60),
		AllowedOrigins:     parseOrigins(envOr("ALLOWED_ORIGINS", "*")),

		TwilioAccountSID: strings.TrimSpace(os.Getenv("TWILIO_ACCOUNT_SID")),
		TwilioAuthToken:  strings.TrimSpace(os.Getenv("TWILIO_AUTH_TOKEN")),
		TwilioFromNumber: strings.TrimSpace(os.Getenv("TWILIO_FROM_NUMBER")),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks positive numeric bounds and required invariants.
func (c Config) Validate() error {
	if c.Port == "" {
		return fmt.Errorf("config: PORT must not be empty")
	}
	if c.TrustedProxyHops < 0 {
		return fmt.Errorf("config: TRUSTED_PROXY_HOPS must be >= 0, got %d", c.TrustedProxyHops)
	}
	if c.PromotionThreshold < 1 {
		return fmt.Errorf("config: PROMOTION_THRESHOLD must be >= 1, got %d", c.PromotionThreshold)
	}
	if c.SlotMaxCapacity < 1 {
		return fmt.Errorf("config: SLOT_MAX_CAPACITY must be >= 1, got %d", c.SlotMaxCapacity)
	}
	if c.RateLimitCap < 1 {
		return fmt.Errorf("config: RATE_LIMIT_CAP must be >= 1, got %v", c.RateLimitCap)
	}
	if c.RateLimitRefill <= 0 {
		return fmt.Errorf("config: RATE_LIMIT_REFILL must be > 0, got %v", c.RateLimitRefill)
	}
	if c.SSEGlobalCap < 1 || c.SSEPerIPCap < 1 {
		return fmt.Errorf("config: SSE caps must be >= 1 (global=%d, per_ip=%d)", c.SSEGlobalCap, c.SSEPerIPCap)
	}
	if c.SimCooldownSec < 0 {
		return fmt.Errorf("config: SIM_COOLDOWN_SEC must be >= 0, got %d", c.SimCooldownSec)
	}
	if c.IPHMACPepper == "" {
		return fmt.Errorf("config: IP_HMAC_PEPPER must not be empty")
	}
	return nil
}

func envOr(key, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envFloat(key string, fallback float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func parseOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimRight(strings.TrimSpace(p), "/")
		if trimmed == "" {
			continue
		}
		if trimmed != "*" {
			lower := strings.ToLower(trimmed)
			if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
				trimmed = "https://" + trimmed
			}
		}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return []string{"*"}
	}
	return out
}
