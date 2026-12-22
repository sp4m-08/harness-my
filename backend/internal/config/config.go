package config

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds runtime settings loaded from environment variables, .env files,
// or local desktop defaults under the user's OS config directory.
type Config struct {
	Port                string
	DatabaseDriver      string // "postgres" or "sqlite"
	DatabaseURL         string
	DatabaseURLUnpooled string
	SQLitePath          string
	DataDir             string
	JWTSecret           string
	EncryptionKey       []byte // 32 bytes for AES-256-GCM
	CORSOrigin          string
	WorkspacesRoot      string
	SandboxImage        string
	SandboxMode         string // "hybrid" | "docker" | "local"
	AllowHostPicker     bool
	CookieSecure        bool
	OpenRouterBaseURL   string
	OpenAIBaseURL       string
}

type localSecrets struct {
	JWTSecret     string `json:"jwt_secret"`
	EncryptionHex string `json:"encryption_hex"`
}

// Load reads .env.local and .env (walking up to repo root if invoked from backend/)
// and falls back cleanly to zero-setup local SQLite + per-user app data when DATABASE_URL is absent.
func Load() (Config, error) {
	loadEnvFiles()

	dataDir := getEnv("HARNESS_DATA_DIR", defaultDataDir())
	if absData, err := filepath.Abs(dataDir); err == nil {
		dataDir = absData
	}

	port := getEnv("PORT", "8080")
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	dbUnpooled := getEnv("DATABASE_URL_UNPOOLED", dbURL)
	driver := strings.ToLower(getEnv("DB_DRIVER", ""))
	if driver == "" {
		if dbURL != "" {
			driver = "postgres"
		} else {
			driver = "sqlite"
		}
	}

	sqlitePath := getEnv("SQLITE_PATH", filepath.Join(dataDir, "harness.db"))
	if absSQL, err := filepath.Abs(sqlitePath); err == nil {
		sqlitePath = absSQL
	}

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	encHex := strings.TrimSpace(os.Getenv("API_KEY_ENCRYPTION_KEY"))

	// In local/desktop mode without explicit secrets, auto-provision and persist
	// per-machine secrets in <dataDir>/secrets.json so zero config is needed.
	if jwtSecret == "" || encHex == "" {
		if driver == "sqlite" || strings.EqualFold(os.Getenv("HARNESS_AUTO_SECRETS"), "true") {
			sec, err := ensureLocalSecrets(filepath.Join(dataDir, "secrets.json"))
			if err != nil {
				return Config{}, fmt.Errorf("load local secrets: %w", err)
			}
			if jwtSecret == "" {
				jwtSecret = sec.JWTSecret
			}
			if encHex == "" {
				encHex = sec.EncryptionHex
			}
		}
	}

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

	defaultWS := filepath.Join(dataDir, "workspaces")
	if driver == "postgres" {
		defaultWS = "./workspaces"
	}
	wsRoot := getEnv("WORKSPACES_ROOT", defaultWS)
	absWS, err := filepath.Abs(wsRoot)
	if err == nil {
		wsRoot = absWS
	}

	allowPicker := driver == "sqlite" || strings.EqualFold(os.Getenv("ALLOW_HOST_WORKSPACE_PICKER"), "true")

	return Config{
		Port:                port,
		DatabaseDriver:      driver,
		DatabaseURL:         dbURL,
		DatabaseURLUnpooled: dbUnpooled,
		SQLitePath:          sqlitePath,
		DataDir:             dataDir,
		JWTSecret:           jwtSecret,
		EncryptionKey:       encKey,
		CORSOrigin:          getEnv("CORS_ORIGIN", "http://localhost:5173"),
		WorkspacesRoot:      wsRoot,
		SandboxImage:        getEnv("SANDBOX_IMAGE", "harness-sandbox:latest"),
		SandboxMode:         getEnv("SANDBOX_MODE", "hybrid"),
		AllowHostPicker:     allowPicker,
		CookieSecure:        getEnv("COOKIE_SECURE", "false") == "true",
		OpenRouterBaseURL:   getEnv("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
		OpenAIBaseURL:       getEnv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
	}, nil
}

func defaultDataDir() string {
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "AgentHarness")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".agent-harness")
	}
	return "./.agent-harness"
}

func ensureLocalSecrets(path string) (localSecrets, error) {
	if raw, err := os.ReadFile(path); err == nil {
		var s localSecrets
		if json.Unmarshal(raw, &s) == nil && s.JWTSecret != "" && len(s.EncryptionHex) == 64 {
			return s, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return localSecrets{}, err
	}
	jwtBuf := make([]byte, 32)
	encBuf := make([]byte, 32)
	if _, err := rand.Read(jwtBuf); err != nil {
		return localSecrets{}, err
	}
	if _, err := rand.Read(encBuf); err != nil {
		return localSecrets{}, err
	}
	s := localSecrets{
		JWTSecret:     hex.EncodeToString(jwtBuf),
		EncryptionHex: hex.EncodeToString(encBuf),
	}
	raw, _ := json.MarshalIndent(s, "", "  ")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return localSecrets{}, err
	}
	return s, nil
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
