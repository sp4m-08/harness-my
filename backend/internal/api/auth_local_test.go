package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"harness_custom/internal/config"
	"harness_custom/internal/sandbox"
	"harness_custom/internal/skills"
	"harness_custom/internal/store"
	"harness_custom/internal/tools"
)

func TestSQLiteModeAutoAuthenticatesWithoutSignup(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.OpenSQLite(ctx, filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	reg, err := config.LoadRegistry()
	if err != nil {
		t.Fatalf("load registry: %v", err)
	}
	cfg := config.Config{
		DatabaseDriver:  "sqlite",
		JWTSecret:       "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		EncryptionKey:   []byte("0123456789abcdef0123456789abcdef"),
		WorkspacesRoot:  filepath.Join(tmp, "ws"),
		AllowHostPicker: true,
		SandboxMode:     "local",
	}
	rt := NewSessionRuntime(st, NewBroker(), cfg, reg, tools.NewDefaultRegistry(), skills.Discover(), sandbox.NewLocalSandbox(), nil)
	router := NewRouter(cfg, reg, st, rt, NewBroker())

	// 1. No cookie -> /api/auth/me auto-provisions local profile and sets cookie.
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK in sqlite mode, got %d body=%s", rec.Code, rec.Body.String())
	}
	var meBody struct {
		LocalMode bool `json:"local_mode"`
		User      struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &meBody); err != nil {
		t.Fatalf("decode /me: %v", err)
	}
	if !meBody.LocalMode || meBody.User.ID == "" || !strings.HasSuffix(meBody.User.Email, "@local.desktop") {
		t.Fatalf("unexpected local profile payload: %+v", meBody)
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatalf("expected session cookie to be issued automatically")
	}

	// 2. Creating a session without signing up succeeds directly in sqlite mode.
	createReq := httptest.NewRequest(http.MethodPost, "/api/sessions", strings.NewReader(`{"title":"Local App"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d body=%s", createRec.Code, createRec.Body.String())
	}

	// 3. Postgres mode remains strict (401 without cookie).
	pgCfg := cfg
	pgCfg.DatabaseDriver = "postgres"
	pgRouter := NewRouter(pgCfg, reg, st, rt, NewBroker())
	pgReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	pgRec := httptest.NewRecorder()
	pgRouter.ServeHTTP(pgRec, pgReq)
	if pgRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 in postgres mode without cookie, got %d", pgRec.Code)
	}
}
