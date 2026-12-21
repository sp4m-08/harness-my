package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds runtime settings loaded from environment variables and .env files.
type Config struct {
	Port                string
	DatabaseURL         string
	DatabaseURLUnpooled string
	JWTSecret           string
	EncryptionKey       []byte // 32 bytes for AES-256-GCM
	CORSOrigin          string
	WorkspacesRoot      string
	SandboxImage        string
	SandboxMode         string // "docker" or "disabled"
	CookieSecure        bool
	OpenRouterBaseURL   string
	OpenAIBaseURL       string
}

// Load reads .env.local and .env (walking up to repo root if invoked from backend/)
// without overwriting variables already set in the process environment.
func Load() (Config, error) {
	loadEnvFiles()

	port := getEnv("PORT", "8080")
	dbURL := os.Getenv("DATABASE_URL")
	dbUnpooled := getEnv("DATABASE_URL_UNPOOLED", dbURL)
	jwtSecret := os.Getenv("JWT_SECRET")

	encHex := strings.TrimSpace(os.Getenv("API_KEY_ENCRYPTION_KEY"))
	var encKey []byte
	if encHex != "" {
		decoded, err := hex.DecodeString(encHex)
		if err != nil || len(decoded) != 32 {
			return Config{}, fmt.Errorf("API_KEY_ENCRYPTION_KEY must be 64 hex characters (32 bytes)")
		}
		encKey = decoded
	} else if jwtSecret != "" {
		// Deterministic fallback for local dev if API_KEY_ENCRYPTION_KEY is omitted.
		sum := sha256.Sum256([]byte("harness_custom_enc:" + jwtSecret))
		encKey = sum[:]
	}

	wsRoot := getEnv("WORKSPACES_ROOT", "./workspaces")
	absWS, err := filepath.Abs(wsRoot)
	if err == nil {
		wsRoot = absWS
	}

	return Config{
		Port:                port,
		DatabaseURL:         dbURL,
		DatabaseURLUnpooled: dbUnpooled,
		JWTSecret:           jwtSecret,
		EncryptionKey:       encKey,
		CORSOrigin:          getEnv("CORS_ORIGIN", "http://localhost:5173"),
		WorkspacesRoot:      wsRoot,
		SandboxImage:        getEnv("SANDBOX_IMAGE", "harness-sandbox:latest"),
		SandboxMode:         getEnv("SANDBOX_MODE", "docker"),
		CookieSecure:        getEnv("COOKIE_SECURE", "false") == "true",
		OpenRouterBaseURL:   getEnv("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
		OpenAIBaseURL:       getEnv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
	}, nil
}

func loadEnvFiles() {
	candidates := []string{
		".env.local",
		".env",
		filepath.Join("..", ".env.local"),
		filepath.Join("..", ".env"),
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			_ = godotenv.Load(path)
		}
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
