# Deployment & Security Notes (Milestone 7)

## Architecture Summary
- **Backend**: Go (`cmd/server`) using Gin + SSE + `pgx/v5`.
- **Database**: Lakebase Postgres on Neon (`DATABASE_URL` pooled for runtime queries via `pgxpool`, `DATABASE_URL_UNPOOLED` direct for DDL migrations).
- **Frontend**: React + TypeScript + Vite + Tailwind CSS + shadcn/ui (`ParticleAgent` in `src/components/ui/particle-agent.tsx`).
- **Sandbox**: Per-session Docker container (`sandbox/Dockerfile`) with `--network=none`, `--user 1000:1000`, `--cap-drop=ALL`, `--security-opt no-new-privileges`, `--cpus=1.0`, `--memory=512m`, `--pids-limit=64`, `--read-only`.

## Environment Variables
- `DATABASE_URL`: Neon pooled connection string (`-pooler`).
- `DATABASE_URL_UNPOOLED`: Neon direct connection string for `store.Migrate`.
- `JWT_SECRET`: Strong random HMAC-SHA256 signing secret.
- `API_KEY_ENCRYPTION_KEY`: 64-char hex key (32 bytes) for AES-256-GCM encryption of stored user API keys.
- `COOKIE_SECURE=true` in HTTPS production deployments.
- `CORS_ORIGIN`: Exact frontend origin (e.g., `https://app.example.com`).

## Production Hardening Checklist
1. Build the sandbox image before enabling `run_command` in production:
   ```bash
   docker build -t harness-sandbox:latest ./sandbox
   ```
2. Run the backend outside any privileged container or ensure host Docker isolation does not expose `/var/run/docker.sock` to user workloads.
3. Keep `.env.local` out of version control (`.gitignore` excludes `.env` and `.env.*`).
4. Terminate TLS at a reverse proxy (Caddy/Nginx/Cloudflare) that disables response buffering (`X-Accel-Buffering: no`) for `/api/sessions/:id/events` SSE streams.
