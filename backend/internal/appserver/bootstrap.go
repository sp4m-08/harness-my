package appserver

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"harness_custom/internal/api"
	"harness_custom/internal/config"
	"harness_custom/internal/model"
	"harness_custom/internal/sandbox"
	"harness_custom/internal/skills"
	"harness_custom/internal/store"
	"harness_custom/internal/tools"
)

// Options configures server startup for both headless server and Wails desktop modes.
type Options struct {
	ListenAddr    string
	StaticFS      fs.FS
	PickDirectory func(ctx context.Context) (string, error)
}

// RunningServer bundles the live HTTP server, base URL, and cleanup hook.
type RunningServer struct {
	URL    string
	Server *http.Server
	Store  store.Repository
}

func (r *RunningServer) Shutdown(ctx context.Context) {
	if r == nil {
		return
	}
	if r.Server != nil {
		_ = r.Server.Shutdown(ctx)
	}
	if r.Store != nil {
		r.Store.Close()
	}
}

// Start initializes config, Postgres or embedded SQLite persistence, hybrid sandbox,
// skills registry, Gin router, and starts listening without blocking.
func Start(opts Options) (*RunningServer, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}
	if err := os.MkdirAll(cfg.WorkspacesRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create workspaces root: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var st store.Repository
	switch cfg.DatabaseDriver {
	case "sqlite":
		sqlStore, sErr := store.OpenSQLite(ctx, cfg.SQLitePath)
		if sErr != nil {
			return nil, fmt.Errorf("open sqlite (%s): %w", cfg.SQLitePath, sErr)
		}
		st = sqlStore
		log.Printf("persistence: sqlite (%s)", cfg.SQLitePath)
	default:
		if cfg.DatabaseURL == "" {
			return nil, fmt.Errorf("DATABASE_URL is required when DB_DRIVER=postgres")
		}
		if mErr := store.Migrate(ctx, cfg.DatabaseURLUnpooled); mErr != nil {
			return nil, fmt.Errorf("apply migrations: %w", mErr)
		}
		pgStore, pErr := store.OpenPool(ctx, cfg.DatabaseURL)
		if pErr != nil {
			return nil, fmt.Errorf("connect database pool: %w", pErr)
		}
		st = pgStore
		log.Printf("persistence: postgres")
	}
	_ = st.ResetStaleSessions(ctx)

	reg, err := config.LoadRegistry()
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("load registry: %w", err)
	}

	providers := map[string]model.Provider{
		"openrouter": model.NewOpenRouterProvider(cfg.OpenRouterBaseURL),
		"openai":     model.NewOpenAIProvider(cfg.OpenAIBaseURL),
		"anthropic":  model.NewAnthropicProvider(""),
	}

	var sbx sandbox.Sandbox
	switch strings.ToLower(cfg.SandboxMode) {
	case "docker":
		sbx = sandbox.NewDockerSandbox(cfg.SandboxImage)
	case "local":
		sbx = sandbox.NewLocalSandbox()
	default:
		sbx = sandbox.NewHybridSandbox(cfg.SandboxImage)
	}

	skillCat := skills.Discover()
	log.Printf("discovered %d harness skills from %s", len(skillCat.List()), skillCat.Root())

	broker := api.NewBroker()
	rt := api.NewSessionRuntime(st, broker, cfg, reg, tools.NewDefaultRegistryWithSkills(skillCat), skillCat, sbx, providers)
	if opts.StaticFS != nil {
		gin.SetMode(gin.ReleaseMode)
	}
	router := api.NewRouterWithOptions(cfg, reg, st, rt, broker, api.RouterOptions{
		StaticFS:      opts.StaticFS,
		PickDirectory: opts.PickDirectory,
	})

	addr := opts.ListenAddr
	if addr == "" {
		addr = ":" + cfg.Port
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("listen %s: %w", addr, err)
	}

	srv := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("http server error: %v", err)
		}
	}()

	url := fmt.Sprintf("http://%s", ln.Addr().String())
	if strings.HasPrefix(addr, ":") {
		url = fmt.Sprintf("http://localhost%s", addr)
	}
	return &RunningServer{
		URL:    url,
		Server: srv,
		Store:  st,
	}, nil
}
