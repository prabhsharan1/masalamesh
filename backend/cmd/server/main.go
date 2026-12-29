package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/prabhsharan1/masalamesh/backend/internal/api"
	"github.com/prabhsharan1/masalamesh/backend/internal/cache"
	"github.com/prabhsharan1/masalamesh/backend/internal/config"
	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
	"github.com/prabhsharan1/masalamesh/backend/internal/llm"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/internal/promotion"
	"github.com/prabhsharan1/masalamesh/backend/internal/rag"
	"github.com/prabhsharan1/masalamesh/backend/internal/store"
	"github.com/prabhsharan1/masalamesh/backend/internal/telemetry"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "err", err)
		os.Exit(1)
	}
	if cfg.UsingDefaultPepper {
		logger.Warn("using default dev IP_HMAC_PEPPER; set a CSPRNG secret in production")
	}

	c, err := corpus.Load(cfg.CorpusPath)
	if err != nil {
		logger.Error("failed to load menu corpus", "err", err)
		os.Exit(1)
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var embedder rag.Embedder = rag.HashEmbedder{}
	if cfg.EmbedBaseURL != "" {
		embedder = rag.NewOpenAICompatEmbedder(cfg.EmbedBaseURL, cfg.EmbedAPIKey, cfg.EmbedModel)
		logger.Info("using OpenAI-compatible HTTP embedder", "base_url", cfg.EmbedBaseURL, "model", cfg.EmbedModel)
	} else if cfg.GeminiAPIKey != "" {
		embedder = rag.NewGeminiEmbedder(cfg.GeminiAPIKey, cfg.GeminiEmbedModel)
	}
	memChunks := rag.NewMemoryChunkStore(rootCtx, c, embedder)

	var faqStore model.FAQStore
	var resStore model.ReservationStore
	var primaryChunks rag.ChunkStore = memChunks
	var pgCleanup func()

	if cfg.DatabaseURL != "" {
		pg, pgErr := store.NewPostgresStore(rootCtx, cfg.DatabaseURL)
		if pgErr != nil {
			logger.Warn("postgres unavailable at startup; using in-memory store fallback", "err", pgErr)
			mem := store.NewMemoryStore(int64(c.CorpusVersion))
			faqStore, resStore = mem, mem
		} else {
			faqStore, resStore = pg, pg
			primaryChunks = pg
			pgCleanup = pg.Close
			chunks, _ := memChunks.ListAllChunks(rootCtx)
			if seedErr := pg.SeedChunks(rootCtx, chunks, c.CorpusVersion); seedErr != nil {
				logger.Warn("failed to seed postgres chunks", "err", seedErr)
			}
		}
	} else {
		mem := store.NewMemoryStore(int64(c.CorpusVersion))
		faqStore, resStore = mem, mem
	}
	if pgCleanup != nil {
		defer pgCleanup()
	}

	var rdb *redis.Client
	var gate *cache.RedisGate
	var tracker *promotion.Tracker
	if cfg.RedisURL != "" {
		opts, parseErr := redis.ParseURL(cfg.RedisURL)
		if parseErr != nil {
			logger.Warn("invalid REDIS_URL; running without Redis L2", "err", parseErr)
		} else {
			opts.ReadTimeout = 10 * time.Second
			opts.WriteTimeout = 10 * time.Second
			opts.MaxRetries = 3
			opts.PoolSize = 6
			opts.ConnMaxIdleTime = 60 * time.Second
			rdb = redis.NewClient(opts)
			defer func() { _ = rdb.Close() }()
			gate = cache.NewRedisGate(rdb, cfg.RateLimitCap, cfg.RateLimitRefill)
			tracker = promotion.NewTracker(rdb, cfg.PromotionThreshold)
		}
	}

	initialVer := int64(c.CorpusVersion)
	if ver, verErr := faqStore.GetCorpusVersion(rootCtx); verErr == nil && ver >= 1 {
		initialVer = ver
	}
	l1 := cache.NewL1Cache(initialVer, cache.DefaultL1MaxEntries, cache.DefaultL1MaxVectors)
	coalescer := cache.NewCoalescer(gate, cache.DefaultLockTTL)
	retriever := rag.NewRetriever(primaryChunks, memChunks, embedder, rag.DefaultTopK)

	var providers []llm.Provider
	if cfg.LLMBaseURL != "" {
		providers = append(providers, llm.NewOpenAICompatProvider(cfg.LLMBaseURL, cfg.GroqAPIKey, cfg.GroqModel))
		logger.Info("using custom OpenAI-compatible LLM provider", "base_url", cfg.LLMBaseURL, "model", cfg.GroqModel)
	} else if cfg.GroqAPIKey != "" {
		providers = append(providers, llm.NewGroqProvider(cfg.GroqAPIKey, cfg.GroqModel))
	}
	if cfg.GeminiAPIKey != "" {
		providers = append(providers, llm.NewGeminiProvider(cfg.GeminiAPIKey, cfg.GeminiModel))
	}
	router := llm.NewRouter(providers...)

	metrics := telemetry.NewMetrics()
	sseHub := telemetry.NewSSEHub(cfg.SSEGlobalCap, cfg.SSEPerIPCap, metrics)

	var rdbUniversal redis.UniversalClient
	if rdb != nil {
		rdbUniversal = rdb
	}
	syncer := cache.NewSyncer(faqStore, l1, rdbUniversal, logger)
	go syncer.Run(rootCtx)

	if rdbUniversal != nil {
		worker := promotion.NewWorker(rdbUniversal, faqStore, l1, gate, cfg.ReplicaID, logger, nil)
		go worker.Run(rootCtx)
	}

	srv := api.NewServer(api.Dependencies{
		Config:    cfg,
		Corpus:    c,
		FAQStore:  faqStore,
		ResStore:  resStore,
		L1:        l1,
		Gate:      gate,
		Coalescer: coalescer,
		Tracker:   tracker,
		Retriever: retriever,
		Embedder:  embedder,
		Router:    router,
		Metrics:   metrics,
		SSE:       sseHub,
		Redis:     rdbUniversal,
		Logger:    logger,
	})

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      0, // Disabled so long-lived SSE streams are not killed.
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("masalamesh gateway listening", "addr", httpServer.Addr, "replica_id", cfg.ReplicaID, "corpus_version", initialVer)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "err", err)
			stop()
		}
	}()

	<-rootCtx.Done()
	logger.Info("shutting down gracefully", "replica_id", cfg.ReplicaID)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	srv.WaitSimulators()
}
