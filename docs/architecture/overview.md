# Architecture Overview

## Baseline
- Modular monolith backend in Go.
- React + TypeScript web client.
- Tauri desktop and React Native mobile are planned workspaces.
- REST for request/response APIs; WebSocket for real-time delivery.
- PostgreSQL as system of record; Redis for ephemeral/cache use; NATS JetStream for asynchronous events.
- S3-compatible object storage for encrypted attachments.
- Cloud and self-hosted deployments share the same release artifact and API contract.

## Important boundaries
1. The server stores encrypted message payloads for E2EE conversations.
2. Private keys remain under client-side control.
3. The server must not receive plaintext message content in E2EE flows.
4. Public channels are not represented as E2EE private conversations.
5. Search over E2EE content is client-side unless a separately reviewed privacy design is adopted.

## Deployment
A single-node Docker Compose environment is for development only. Production requires separate threat modeling, secret management, backups, TLS termination, observability, patching and recovery exercises.
