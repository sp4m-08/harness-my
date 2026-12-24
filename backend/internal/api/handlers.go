package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"harness_custom/internal/agent"
	"harness_custom/internal/auth"
	"harness_custom/internal/config"
	"harness_custom/internal/model"
	"harness_custom/internal/ratelimit"
	"harness_custom/internal/sandbox"
	"harness_custom/internal/store"
	"harness_custom/internal/tools"
)

// RouterOptions customizes optional desktop/standalone server capabilities.
type RouterOptions struct {
	StaticFS      fs.FS
	PickDirectory func(ctx context.Context) (string, error)
}

type Server struct {
	cfg      config.Config
	registry config.Registry
	store    store.Repository
	runtime  *SessionRuntime
	broker   *Broker
	opts     RouterOptions
}

func NewRouter(cfg config.Config, reg config.Registry, st store.Repository, rt *SessionRuntime, broker *Broker) *gin.Engine {
	return NewRouterWithOptions(cfg, reg, st, rt, broker, RouterOptions{})
}

func NewRouterWithOptions(cfg config.Config, reg config.Registry, st store.Repository, rt *SessionRuntime, broker *Broker, opts RouterOptions) *gin.Engine {
	s := &Server{
		cfg:      cfg,
		registry: reg,
		store:    st,
		runtime:  rt,
		broker:   broker,
		opts:     opts,
	}

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(s.corsMiddleware())

	authLimiter := ratelimit.NewLimiter(2, 10)
	apiLimiter := ratelimit.NewLimiter(10, 40)

	apiGroup := r.Group("/api")
	{
		apiGroup.GET("/health", s.health)
		apiGroup.GET("/registry", s.getRegistry)
		apiGroup.GET("/download/desktop", s.downloadDesktop)

		authGroup := apiGroup.Group("/auth")
		authGroup.Use(authLimiter.Middleware(func(c *gin.Context) string { return "ip:" + c.ClientIP() }))
		{
			authGroup.POST("/register", s.register)
			authGroup.POST("/login", s.login)
			authGroup.POST("/logout", s.logout)
			authGroup.GET("/me", s.requireAuth(), s.me)
		}

		protected := apiGroup.Group("")
		protected.Use(s.requireAuth())
		protected.Use(apiLimiter.Middleware(func(c *gin.Context) string { return "user:" + c.GetString("userID") }))
		{
			protected.GET("/keys", s.listKeys)
			protected.PUT("/keys", s.upsertKey)
			protected.DELETE("/keys/:provider", s.deleteKey)
			protected.GET("/keys/:provider/models", s.listProviderModels)

			protected.GET("/sessions", s.listSessions)
			protected.POST("/sessions", s.createSession)
			protected.GET("/sessions/:id", s.getSession)
			protected.PATCH("/sessions/:id", s.updateSession)
			protected.DELETE("/sessions/:id", s.deleteSession)

			protected.POST("/sessions/:id/messages", s.sendMessage)
			protected.POST("/sessions/:id/stop", s.stopRun)
			protected.POST("/sessions/:id/approvals/:approvalId", s.decideApproval)
			protected.GET("/sessions/:id/events", s.streamEvents)

			protected.GET("/fs/info", s.fsInfo)
			protected.GET("/fs/browse", s.browseFS)
			protected.POST("/fs/pick-directory", s.pickDirectory)

			protected.GET("/sessions/:id/files", s.listWorkspaceFiles)
			protected.GET("/sessions/:id/files/content", s.readWorkspaceFile)
			protected.GET("/sessions/:id/diff", s.workspaceDiff)
			protected.GET("/sessions/:id/preview/file/*filepath", s.servePreviewFile)
			protected.POST("/sessions/:id/preview/capture", s.captureGUIPreview)
		}
	}

	if opts.StaticFS != nil {
		r.NoRoute(s.serveEmbeddedSPA(opts.StaticFS))
	}

	return r
}

func (s *Server) corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && (origin == s.cfg.CORSOrigin || s.cfg.CORSOrigin == "*") {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		tok, err := c.Cookie(auth.CookieName)
		if err != nil || strings.TrimSpace(tok) == "" {
			if hdr := c.GetHeader("Authorization"); strings.HasPrefix(hdr, "Bearer ") {
				tok = strings.TrimPrefix(hdr, "Bearer ")
			}
		}
		if strings.TrimSpace(tok) != "" {
			if claims, vErr := auth.VerifyJWT(s.cfg.JWTSecret, tok); vErr == nil {
				if _, uErr := s.store.GetUserByID(c.Request.Context(), claims.UserID); uErr == nil {
					c.Set("userID", claims.UserID)
					c.Set("userEmail", claims.Email)
					c.Next()
					return
				}
			}
		}

		// In local/desktop SQLite mode, auto-provision and authenticate the OS local
		// profile so users never hit a sign-up/login screen on their own hardware.
		if s.cfg.DatabaseDriver == "sqlite" {
			localUser, lErr := s.ensureLocalUser(c.Request.Context())
			if lErr != nil {
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to initialize local profile"})
				return
			}
			newTok, tErr := auth.IssueJWT(s.cfg.JWTSecret, localUser.ID, localUser.Email, 30*24*time.Hour)
			if tErr == nil {
				s.setAuthCookie(c, newTok)
			}
			c.Set("userID", localUser.ID)
			c.Set("userEmail", localUser.Email)
			c.Next()
			return
		}

		if strings.TrimSpace(tok) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired session"})
	}
}

func localProfileEmail() string {
	raw := ""
	if u, err := user.Current(); err == nil && strings.TrimSpace(u.Username) != "" {
		raw = u.Username
		if idx := strings.LastIndexAny(raw, `\/`); idx >= 0 {
			raw = raw[idx+1:]
		}
	}
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("USERNAME"))
	}
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("USER"))
	}
	return safeDirSlug(raw, "local") + "@local.desktop"
}

func (s *Server) ensureLocalUser(ctx context.Context) (store.User, error) {
	email := localProfileEmail()
	if existing, err := s.store.GetUserByEmail(ctx, email); err == nil {
		return existing, nil
	}
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	hash, err := auth.HashPassword(hex.EncodeToString(buf))
	if err != nil {
		return store.User{}, err
	}
	created, err := s.store.CreateUser(ctx, email, hash)
	if err != nil {
		if existing, gErr := s.store.GetUserByEmail(ctx, email); gErr == nil {
			return existing, nil
		}
		return store.User{}, err
	}
	return created, nil
}

func (s *Server) setAuthCookie(c *gin.Context, token string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(auth.CookieName, token, 7*24*3600, "/", "", s.cfg.CookieSecure, true)
}

func (s *Server) health(c *gin.Context) {
	if err := s.store.Ping(c.Request.Context()); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"ok": false, "database": "unreachable"})
		return
	}
	_, hasDesktop := findDesktopBinary()
	c.JSON(http.StatusOK, gin.H{
		"ok":               true,
		"database":         "connected",
		"driver":           s.cfg.DatabaseDriver,
		"desktop_download": hasDesktop,
	})
}

func findDesktopBinary() (string, bool) {
	for _, candidate := range []string{
		filepath.Join("bin", "AgentHarness.exe"),
		filepath.Join("..", "bin", "AgentHarness.exe"),
		filepath.Join("bin", "AgentHarness"),
		filepath.Join("..", "bin", "AgentHarness"),
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	return "", false
}

func (s *Server) downloadDesktop(c *gin.Context) {
	binPath, ok := findDesktopBinary()
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "desktop binary not present on this server"})
		return
	}
	c.FileAttachment(binPath, filepath.Base(binPath))
}

func (s *Server) getRegistry(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"models":    s.registry.Models,
		"modes":     s.registry.Modes,
		"providers": model.BuiltinPresets,
	})
}

func (s *Server) register(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if !strings.Contains(email, "@") || len(body.Password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid email and password (min 8 chars) required"})
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to hash password"})
		return
	}
	user, err := s.store.CreateUser(c.Request.Context(), email, hash)
	if err != nil {
		errLow := strings.ToLower(err.Error())
		if errors.Is(err, store.ErrDuplicate) || strings.Contains(errLow, "duplicate") || strings.Contains(errLow, "unique") || strings.Contains(errLow, "23505") {
			c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create user"})
		return
	}
	tok, err := auth.IssueJWT(s.cfg.JWTSecret, user.ID, user.Email, 7*24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	s.setAuthCookie(c, tok)
	c.JSON(http.StatusCreated, gin.H{"user": user})
}

func (s *Server) login(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	user, err := s.store.GetUserByEmail(c.Request.Context(), email)
	if err != nil || !auth.CheckPassword(user.PasswordHash, body.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}
	tok, err := auth.IssueJWT(s.cfg.JWTSecret, user.ID, user.Email, 7*24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	s.setAuthCookie(c, tok)
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (s *Server) logout(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(auth.CookieName, "", -1, "/", "", s.cfg.CookieSecure, true)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) me(c *gin.Context) {
	user, err := s.store.GetUserByID(c.Request.Context(), c.GetString("userID"))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"user":       user,
		"local_mode": s.cfg.DatabaseDriver == "sqlite",
	})
}

func (s *Server) listKeys(c *gin.Context) {
	keys, err := s.store.ListAPIKeyMeta(c.Request.Context(), c.GetString("userID"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load keys"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"keys": keys})
}

func normalizeProviderID(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
		if b.Len() >= 48 {
			break
		}
	}
	return b.String()
}

func (s *Server) upsertKey(c *gin.Context) {
	var body struct {
		Provider  string `json:"provider"`
		APIKey    string `json:"api_key"`
		BaseURL   string `json:"base_url"`
		APIFormat string `json:"api_format"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
		return
	}
	provider := normalizeProviderID(body.Provider)
	rawKey := strings.TrimSpace(body.APIKey)
	if provider == "" || rawKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provider name and non-empty api_key required"})
		return
	}

	resolvedURL, resolvedFormat := model.ResolveProviderDefaults(provider, body.BaseURL, body.APIFormat)
	if resolvedURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "base_url is required for custom providers"})
		return
	}
	validatedURL, vErr := model.ValidateBaseURL(resolvedURL, s.cfg.AllowHostPicker)
	if vErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": vErr.Error()})
		return
	}

	ct, nonce, err := auth.EncryptAPIKey(s.cfg.EncryptionKey, rawKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "encryption failed"})
		return
	}
	hint := auth.KeyHint(rawKey)
	if err := s.store.UpsertAPIKey(c.Request.Context(), c.GetString("userID"), provider, ct, nonce, hint, validatedURL, resolvedFormat); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store key"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"provider":   provider,
		"base_url":   validatedURL,
		"api_format": resolvedFormat,
		"key_hint":   hint,
	})
}

func (s *Server) listProviderModels(c *gin.Context) {
	provider := normalizeProviderID(c.Param("provider"))
	if provider == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid provider"})
		return
	}
	ct, nonce, baseURL, apiFormat, err := s.store.GetEncryptedAPIKey(c.Request.Context(), c.GetString("userID"), provider)
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "no API key saved for this provider"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load API key"})
		return
	}
	apiKey, err := auth.DecryptAPIKey(s.cfg.EncryptionKey, ct, nonce)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to decrypt API key"})
		return
	}
	resolvedURL, resolvedFmt := model.ResolveProviderDefaults(provider, baseURL, apiFormat)
	if resolvedURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provider has no base_url configured"})
		return
	}
	modelsList, err := model.FetchModels(c.Request.Context(), resolvedURL, apiKey, resolvedFmt)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to fetch models: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"provider": provider, "models": modelsList})
}

func (s *Server) deleteKey(c *gin.Context) {
	if err := s.store.DeleteAPIKey(c.Request.Context(), c.GetString("userID"), c.Param("provider")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete key"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) listSessions(c *gin.Context) {
	items, err := s.store.ListSessions(c.Request.Context(), c.GetString("userID"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list sessions"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sessions": items})
}

func (s *Server) createSession(c *gin.Context) {
	var body struct {
		Title           string `json:"title"`
		Provider        string `json:"provider"`
		ModelID         string `json:"model_id"`
		Mode            string `json:"mode"`
		ReasoningEffort string `json:"reasoning_effort"`
		PonytailLevel   string `json:"ponytail_level"`
		AutoApprove     bool   `json:"auto_approve"`
		WorkspacePath   string `json:"workspace_path"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
		return
	}
	if body.Provider == "" {
		body.Provider = "openrouter"
	}
	if body.ModelID == "" {
		body.ModelID = "google/gemma-4-31b-it:free"
	}
	if body.Mode == "" {
		body.Mode = "action"
	}
	if body.Title == "" {
		body.Title = "New coding session"
	}
	ponytail := validatePonytail(body.PonytailLevel)

	provider := normalizeProviderID(body.Provider)
	modelID := strings.TrimSpace(body.ModelID)
	if provider == "" || modelID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provider and model_id are required"})
		return
	}
	modelSpec := s.registry.ResolveModel(provider, modelID)
	if _, ok := s.registry.FindMode(body.Mode); !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported mode"})
		return
	}
	effort := ""
	if modelSpec.SupportsReasoning && body.ReasoningEffort != "" {
		for _, e := range modelSpec.ReasoningEfforts {
			if e == body.ReasoningEffort {
				effort = e
			}
		}
	}

	userID := c.GetString("userID")
	sessionID := uuid.NewString()
	customWS := strings.TrimSpace(body.WorkspacePath)
	var wsPath string
	if customWS != "" {
		if !s.cfg.AllowHostPicker {
			c.JSON(http.StatusForbidden, gin.H{"error": "custom host directories are disabled in cloud mode"})
			return
		}
		absWS, err := filepath.Abs(customWS)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workspace path"})
			return
		}
		if absWS == filepath.Dir(absWS) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cannot use filesystem root directly as a workspace"})
			return
		}
		if info, statErr := os.Stat(absWS); statErr == nil && !info.IsDir() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "workspace_path must be a directory"})
			return
		}
		wsPath = absWS
		if err := initWorkspace(wsPath, true); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to initialize selected workspace"})
			return
		}
	} else {
		wsPath = filepath.Join(s.userWorkspacesRoot(userID), safeDirSlug(body.Title, "session")+"-"+sessionID[:8])
		if err := initWorkspace(wsPath, false); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create workspace"})
			return
		}
	}

	sess, err := s.store.CreateSession(c.Request.Context(), store.Session{
		ID:              sessionID,
		UserID:          userID,
		Title:           body.Title,
		Provider:        modelSpec.Provider,
		ModelID:         modelSpec.ID,
		Mode:            body.Mode,
		ReasoningEffort: effort,
		PonytailLevel:   ponytail,
		AutoApprove:     body.AutoApprove,
		WorkspacePath:   wsPath,
		Status:          "idle",
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to persist session"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"session": sess})
}

func (s *Server) getSession(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load session"})
		return
	}

	msgs, _ := s.store.ListMessages(c.Request.Context(), sess.ID)
	tcs, _ := s.store.ListToolCalls(c.Request.Context(), sess.ID)
	apprs, _ := s.store.ListApprovals(c.Request.Context(), sess.ID)
	usage, _ := s.store.GetSessionUsage(c.Request.Context(), sess.ID)

	c.JSON(http.StatusOK, gin.H{
		"session":    sess,
		"messages":   msgs,
		"tool_calls": tcs,
		"approvals":  apprs,
		"usage":      usage,
	})
}

func (s *Server) updateSession(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load session"})
		return
	}

	var body struct {
		Title           *string `json:"title"`
		Provider        *string `json:"provider"`
		ModelID         *string `json:"model_id"`
		Mode            *string `json:"mode"`
		ReasoningEffort *string `json:"reasoning_effort"`
		PonytailLevel   *string `json:"ponytail_level"`
		AutoApprove     *bool   `json:"auto_approve"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
		return
	}

	title := sess.Title
	if body.Title != nil && strings.TrimSpace(*body.Title) != "" {
		title = strings.TrimSpace(*body.Title)
	}
	provider := sess.Provider
	if body.Provider != nil {
		provider = *body.Provider
	}
	modelID := sess.ModelID
	if body.ModelID != nil {
		modelID = *body.ModelID
	}
	mode := sess.Mode
	if body.Mode != nil {
		mode = *body.Mode
	}
	effort := sess.ReasoningEffort
	if body.ReasoningEffort != nil {
		effort = *body.ReasoningEffort
	}
	ponytail := sess.PonytailLevel
	if body.PonytailLevel != nil {
		ponytail = validatePonytail(*body.PonytailLevel)
	}
	autoApprove := sess.AutoApprove
	if body.AutoApprove != nil {
		autoApprove = *body.AutoApprove
	}

	normProv := normalizeProviderID(provider)
	trimmedModel := strings.TrimSpace(modelID)
	if normProv == "" || trimmedModel == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provider and model_id are required"})
		return
	}
	modelSpec := s.registry.ResolveModel(normProv, trimmedModel)
	if _, ok := s.registry.FindMode(mode); !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported mode"})
		return
	}
	if !modelSpec.SupportsReasoning {
		effort = ""
	}

	updated, err := s.store.UpdateSessionSettings(c.Request.Context(), sess.ID, sess.UserID, title, modelSpec.Provider, modelSpec.ID, mode, effort, ponytail, autoApprove)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update session"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"session": updated})
}

func (s *Server) deleteSession(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	s.runtime.Stop(sess.ID)
	_ = s.runtime.sandbox.Stop(c.Request.Context(), sess.ID)
	if err := s.store.DeleteSession(c.Request.Context(), sess.ID, sess.UserID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete session"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) sendMessage(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "non-empty content required"})
		return
	}
	if err := s.runtime.StartRun(sess, strings.TrimSpace(body.Content)); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"ok": true})
}

func (s *Server) stopRun(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	stopped := s.runtime.Stop(sess.ID)
	c.JSON(http.StatusOK, gin.H{"stopped": stopped})
}

func (s *Server) decideApproval(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	var body struct {
		Decision string `json:"decision"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || (body.Decision != "approved" && body.Decision != "rejected") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "decision must be 'approved' or 'rejected'"})
		return
	}
	rec, err := s.store.ResolveApproval(c.Request.Context(), c.Param("approvalId"), sess.ID, body.Decision)
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update approval"})
		return
	}
	s.runtime.ResolveApproval(rec.ID, body.Decision)
	s.broker.Publish(sess.ID, agent.AgentEvent{
		Type: "approval.resolved",
		Data: map[string]any{"approval_id": rec.ID, "decision": body.Decision},
	})
	c.JSON(http.StatusOK, gin.H{"approval": rec})
}

func (s *Server) streamEvents(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	ch, unsub := s.broker.Subscribe(sess.ID)
	defer unsub()

	// Send initial snapshot status so UI syncs immediately on connect.
	writeSSE(c.Writer, "session.status", map[string]any{
		"status": sess.Status,
		"mode":   sess.Mode,
	})
	c.Writer.Flush()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-keepalive.C:
			_, _ = c.Writer.Write([]byte(": ping\n\n"))
			c.Writer.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			writeSSE(c.Writer, ev.Type, ev.Data)
			c.Writer.Flush()
		}
	}
}

func writeSSE(w io.Writer, eventType string, data map[string]any) {
	payload, _ := json.Marshal(data)
	_, _ = w.Write([]byte("event: " + eventType + "\ndata: " + string(payload) + "\n\n"))
}

func (s *Server) listWorkspaceFiles(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	type fileNode struct {
		Path    string `json:"path"`
		IsDir   bool   `json:"is_dir"`
		Size    int64  `json:"size"`
		ModTime int64  `json:"mod_time,omitempty"`
	}
	nodes := make([]fileNode, 0)
	_ = filepath.WalkDir(sess.WorkspacePath, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || p == sess.WorkspacePath {
			return nil
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == ".harness_logs") {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(sess.WorkspacePath, p)
		var size int64
		var modTime int64
		if info, iErr := d.Info(); iErr == nil && !d.IsDir() {
			size = info.Size()
			modTime = info.ModTime().UnixMilli()
		}
		nodes = append(nodes, fileNode{
			Path:    filepath.ToSlash(rel),
			IsDir:   d.IsDir(),
			Size:    size,
			ModTime: modTime,
		})
		if len(nodes) >= 500 {
			return fs.SkipAll
		}
		return nil
	})
	c.JSON(http.StatusOK, gin.H{"files": nodes})
}

func (s *Server) readWorkspaceFile(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	target, err := tools.SafeResolve(sess.WorkspacePath, c.Query("path"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
		return
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "binary file cannot be previewed"})
		return
	}
	if len(raw) > 200*1024 {
		raw = raw[:200*1024]
	}
	c.JSON(http.StatusOK, gin.H{"path": c.Query("path"), "content": string(raw)})
}

func (s *Server) workspaceDiff(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	diffOut := ""
	if _, err := os.Stat(filepath.Join(sess.WorkspacePath, ".git")); err == nil {
		cmd := exec.Command("git", "-C", sess.WorkspacePath, "diff", "--no-color")
		out, _ := cmd.Output()
		statusCmd := exec.Command("git", "-C", sess.WorkspacePath, "status", "--short")
		stOut, _ := statusCmd.Output()
		diffOut = strings.TrimSpace(string(stOut) + "\n\n" + string(out))
	}
	c.JSON(http.StatusOK, gin.H{"diff": diffOut})
}

func validatePonytail(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "lite", "full", "ultra", "off":
		return strings.ToLower(strings.TrimSpace(level))
	default:
		return "full"
	}
}

func (s *Server) servePreviewFile(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	rel := strings.TrimPrefix(c.Param("filepath"), "/")
	if rel == "" {
		rel = "index.html"
	}
	target, err := tools.SafeResolve(sess.WorkspacePath, rel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
		return
	}
	ext := strings.ToLower(filepath.Ext(target))
	ctype := mime.TypeByExtension(ext)
	switch ext {
	case ".html", ".htm":
		ctype = "text/html; charset=utf-8"
		c.Header("Content-Security-Policy", "sandbox allow-scripts")
	case ".js", ".mjs":
		ctype = "application/javascript; charset=utf-8"
	case ".css":
		ctype = "text/css; charset=utf-8"
	case ".png":
		ctype = "image/png"
	case ".svg":
		ctype = "image/svg+xml"
	}
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, ctype, raw)
}

func (s *Server) captureGUIPreview(c *gin.Context) {
	sess, err := s.store.GetSessionForUser(c.Request.Context(), c.Param("id"), c.GetString("userID"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Path) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path is required"})
		return
	}
	target, err := tools.SafeResolve(sess.WorkspacePath, body.Path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if _, err := os.Stat(target); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "script not found"})
		return
	}
	rel, _ := filepath.Rel(sess.WorkspacePath, target)
	rel = filepath.ToSlash(rel)

	if _, err := s.runtime.sandbox.EnsureStarted(c.Request.Context(), sess.ID, sess.WorkspacePath); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}
	if hs, ok := s.runtime.sandbox.(*sandbox.HybridSandbox); ok && !hs.IsDockerSession(sess.ID) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Python Xvfb GUI capture requires Docker with harness-sandbox:latest; HTML/JS web previews work natively without Docker.",
		})
		return
	}
	cmd := fmt.Sprintf(
		"Xvfb :99 -screen 0 800x600x24 -nolisten tcp </dev/null >/tmp/xvfb.log 2>&1 & XPID=$!; sleep 1; DISPLAY=:99 python3 %q </dev/null >/tmp/gui.log 2>&1 & APID=$!; sleep 2; DISPLAY=:99 import -window root .preview.png </dev/null >/tmp/imp.log 2>&1; RC=$?; kill $APID $XPID 2>/dev/null || true; if [ $RC -ne 0 ]; then cat /tmp/gui.log /tmp/imp.log /tmp/xvfb.log; exit $RC; fi",
		rel,
	)
	res, err := s.runtime.sandbox.Exec(c.Request.Context(), sess.ID, cmd, 15*time.Second)
	if err != nil || res.ExitCode != 0 {
		msg := res.Output
		if err != nil {
			msg = err.Error()
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to render GUI preview: " + strings.TrimSpace(msg)})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"image_url": fmt.Sprintf("/api/sessions/%s/preview/file/.preview.png?t=%d", sess.ID, time.Now().UnixMilli()),
	})
}

func initWorkspace(wsPath string, existingCustom bool) error {
	if err := os.MkdirAll(wsPath, 0o755); err != nil {
		return err
	}
	if existingCustom {
		return nil
	}
	// Seed a tiny starter README if empty and initialize git for live diff view.
	readme := filepath.Join(wsPath, "README.md")
	if _, err := os.Stat(readme); os.IsNotExist(err) {
		_ = os.WriteFile(readme, []byte("# Session Workspace\n\nAsk the agent to inspect, create, or test files here.\n"), 0o644)
	}
	if _, err := os.Stat(filepath.Join(wsPath, ".git")); os.IsNotExist(err) {
		_ = exec.Command("git", "-C", wsPath, "init").Run()
		_ = exec.Command("git", "-C", wsPath, "config", "user.email", "sandbox@local").Run()
		_ = exec.Command("git", "-C", wsPath, "config", "user.name", "Sandbox").Run()
		_ = exec.Command("git", "-C", wsPath, "add", ".").Run()
		_ = exec.Command("git", "-C", wsPath, "commit", "-m", "init workspace").Run()
	}
	return nil
}

func (s *Server) userWorkspacesRoot(userID string) string {
	return filepath.Join(s.cfg.WorkspacesRoot, "users", safeDirSlug(userID, "user"))
}

func safeDirSlug(raw, fallback string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteRune('-')
		}
		if b.Len() >= 28 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return fallback
	}
	return out
}

func (s *Server) fsInfo(c *gin.Context) {
	root := s.userWorkspacesRoot(c.GetString("userID"))
	_ = os.MkdirAll(root, 0o755)
	c.JSON(http.StatusOK, gin.H{
		"allow_host_picker":    s.cfg.AllowHostPicker,
		"native_picker":        s.opts.PickDirectory != nil,
		"user_workspaces_root": root,
		"data_dir":             s.cfg.DataDir,
		"database_driver":      s.cfg.DatabaseDriver,
		"sandbox_mode":         s.cfg.SandboxMode,
	})
}

func (s *Server) pickDirectory(c *gin.Context) {
	if !s.cfg.AllowHostPicker {
		c.JSON(http.StatusForbidden, gin.H{"error": "host directory picker disabled"})
		return
	}
	if s.opts.PickDirectory == nil {
		c.JSON(http.StatusNotImplemented, gin.H{"supported": false, "error": "native picker unavailable in browser mode"})
		return
	}
	picked, err := s.opts.PickDirectory(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"supported": true, "path": picked})
}

func (s *Server) browseFS(c *gin.Context) {
	if !s.cfg.AllowHostPicker {
		c.JSON(http.StatusForbidden, gin.H{"error": "host filesystem browsing disabled"})
		return
	}
	userRoot := s.userWorkspacesRoot(c.GetString("userID"))
	_ = os.MkdirAll(userRoot, 0o755)

	target := strings.TrimSpace(c.Query("path"))
	if target == "" {
		target = userRoot
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid path"})
		return
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "directory not found"})
		return
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "cannot read directory"})
		return
	}

	type dirEntry struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	dirs := make([]dirEntry, 0)
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dirs = append(dirs, dirEntry{
			Name: entry.Name(),
			Path: filepath.Join(abs, entry.Name()),
		})
		if len(dirs) >= 200 {
			break
		}
	}

	parent := filepath.Dir(abs)
	if parent == abs {
		parent = ""
	}

	type shortcut struct {
		Label string `json:"label"`
		Path  string `json:"path"`
	}
	shortcuts := []shortcut{
		{Label: "My Harness Workspaces", Path: userRoot},
	}
	if home, hErr := os.UserHomeDir(); hErr == nil && home != "" {
		shortcuts = append(shortcuts, shortcut{Label: "Home", Path: home})
		for _, sub := range []string{"Desktop", "Documents", "Projects"} {
			cand := filepath.Join(home, sub)
			if st, sErr := os.Stat(cand); sErr == nil && st.IsDir() {
				shortcuts = append(shortcuts, shortcut{Label: sub, Path: cand})
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"current":   abs,
		"parent":    parent,
		"dirs":      dirs,
		"shortcuts": shortcuts,
	})
}

func (s *Server) serveEmbeddedSPA(staticFS fs.FS) gin.HandlerFunc {
	fileServer := http.FileServer(http.FS(staticFS))
	indexBytes, _ := fs.ReadFile(staticFS, "index.html")
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") || c.Request.URL.Path == "/api" {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		rel := strings.TrimPrefix(c.Request.URL.Path, "/")
		if rel != "" {
			if info, err := fs.Stat(staticFS, rel); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(c.Writer, c.Request)
				return
			}
		}
		if len(indexBytes) > 0 {
			c.Data(http.StatusOK, "text/html; charset=utf-8", indexBytes)
			return
		}
		c.String(http.StatusNotFound, "frontend bundle not found")
	}
}
