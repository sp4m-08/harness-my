package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"harness_custom/internal/api"
	"harness_custom/internal/config"
	"harness_custom/internal/model"
	"harness_custom/internal/sandbox"
	"harness_custom/internal/skills"
	"harness_custom/internal/store"
	"harness_custom/internal/tools"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is required (run `neon deploy` or set .env.local)")
	}
	if cfg.JWTSecret == "" {
		log.Fatal("JWT_SECRET is required")
	}

	reg, err := config.LoadRegistry()
	if err != nil {
		log.Fatalf("load registry: %v", err)
	}

	if err := os.MkdirAll(cfg.WorkspacesRoot, 0o755); err != nil {
		log.Fatalf("create workspaces root: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := store.Migrate(ctx, cfg.DatabaseURLUnpooled); err != nil {
		cancel()
		log.Fatalf("apply migrations: %v", err)
	}
	st, err := store.OpenPool(ctx, cfg.DatabaseURL)
	if err == nil {
		_ = st.ResetStaleSessions(ctx)
	}
	cancel()
	if err != nil {
		log.Fatalf("connect database pool: %v", err)
	}
	defer st.Close()

	providers := map[string]model.Provider{
		"openrouter": model.NewOpenRouterProvider(cfg.OpenRouterBaseURL),
		"openai":     model.NewOpenAIProvider(cfg.OpenAIBaseURL),
	}

	broker := api.NewBroker()
	sbx := sandbox.NewDockerSandbox(cfg.SandboxImage)
	skillCat := skills.Discover()
	log.Printf("discovered %d harness skills from %s", len(skillCat.List()), skillCat.Root())
	rt := api.NewSessionRuntime(st, broker, cfg, reg, tools.NewDefaultRegistryWithSkills(skillCat), skillCat, sbx, providers)
	router := api.NewRouter(cfg, reg, st, rt, broker)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("backend listening on http://localhost:%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, syscall.SIGINT, syscall.SIGTERM)
	<-stopCh

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
}
