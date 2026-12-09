# MESSENGER

Independent, secure, cross-platform messaging platform.

> Status: pre-development / Phase 0. This repository contains a foundation scaffold, not a production-ready messenger.

## Principles
- End-to-end encryption by default for supported private conversations.
- No custom cryptographic algorithms.
- Cloud and self-hosted deployments from a shared release.
- Modular monolith first; extract services only when justified by measured needs.
- Security and privacy are release requirements, not marketing claims.

## Repository layout
- `backend/` Go API bootstrap
- `apps/web/` React + TypeScript web client bootstrap
- `apps/desktop/` Desktop app planning placeholder (Tauri)
- `apps/mobile/` Mobile app planning placeholder (React Native)
- `infrastructure/` local and deployment configuration
- `docs/` architecture, security and ADRs

## Requirements
- Go 1.23+
- Node.js 22+
- Docker Compose v2
- Make (optional)

## Local development
1. Copy `.env.example` to `.env` and change every development secret.
2. Start dependencies: `docker compose up -d postgres redis nats`.
3. Start API: `cd backend && go run ./cmd/server`.
4. Start web client: `cd apps/web && npm install && npm run dev`.

The API bootstrap intentionally exposes only `/healthz`. Authentication, messaging and cryptography are not implemented yet.

## License
The project is intended to be distributed under GNU AGPL-3.0-or-later. See `LICENSE`.
Third-party dependencies retain their own licenses. Review dependency and asset licenses before distribution.
