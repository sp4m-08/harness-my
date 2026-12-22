package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"harness_custom/internal/appserver"
)

//go:embed all:loader
var loaderFS embed.FS

//go:embed all:frontend_dist
var distFS embed.FS

type DesktopApp struct {
	mu     sync.RWMutex
	ctx    context.Context
	server *appserver.RunningServer
}

func (a *DesktopApp) pickDirectory(_ context.Context) (string, error) {
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx == nil {
		return "", fmt.Errorf("desktop window not ready")
	}
	home, _ := os.UserHomeDir()
	return wailsRuntime.OpenDirectoryDialog(ctx, wailsRuntime.OpenDialogOptions{
		Title:            "Select Session Workspace Folder",
		DefaultDirectory: home,
	})
}

func (a *DesktopApp) startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
}

func (a *DesktopApp) domReady(ctx context.Context) {
	if a.server != nil && a.server.URL != "" {
		wailsRuntime.WindowExecJS(ctx, fmt.Sprintf("window.location.replace(%q);", a.server.URL))
	}
}

func (a *DesktopApp) shutdown(_ context.Context) {
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a.server.Shutdown(shutCtx)
}

func main() {
	// Desktop defaults to local SQLite + zero-config secrets unless the user
	// explicitly sets DATABASE_URL in their environment.
	if os.Getenv("DB_DRIVER") == "" && os.Getenv("DATABASE_URL") == "" {
		_ = os.Setenv("DB_DRIVER", "sqlite")
	}

	subLoader, err := fs.Sub(loaderFS, "loader")
	if err != nil {
		log.Fatal(err)
	}
	subDist, err := fs.Sub(distFS, "frontend_dist")
	if err != nil {
		log.Fatal(err)
	}

	app := &DesktopApp{}
	rs, err := appserver.Start(appserver.Options{
		ListenAddr:    "127.0.0.1:0",
		StaticFS:      subDist,
		PickDirectory: app.pickDirectory,
	})
	if err != nil {
		log.Fatalf("start desktop backend: %v", err)
	}
	app.server = rs

	err = wails.Run(&options.App{
		Title:     "Agent Harness",
		Width:     1380,
		Height:    860,
		MinWidth:  980,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: subLoader,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 9, B: 11, A: 1},
		OnStartup:        app.startup,
		OnDomReady:       app.domReady,
		OnShutdown:       app.shutdown,
	})
	if err != nil {
		app.shutdown(context.Background())
		log.Fatal(err)
	}
}
