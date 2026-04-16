# Repository Guidelines

## Project Structure & Module Organization
This repository has three main apps. `backend/` is the Hertz + Eino API service; keep HTTP handlers in `api/`, business logic in `internal/service/`, data access in `internal/repository/`, and agent/tool code in `chatApp/`. `frontend/` is a Next.js 14 app-router client with pages under `src/app/`, shared UI in `src/components/`, API wrappers in `src/services/api/`, and state in `src/store/`. `mcpserver/` is the Go MCP tool server. Root files such as `docker-compose*.yml` and `nginx.conf` wire the local stack, and `backend/deploy/init.sql` bootstraps the database.

## Build, Test, and Development Commands
- `docker compose up --build`: start MySQL, Redis, backend, frontend, and nginx from the repo root.
- `cd backend && go run .`: run the API on port `8888` using `backend/config.yaml`.
- `cd mcpserver && go run . -config config.yaml`: run the MCP server on port `8080`.
- `cd backend && go test ./...`: run backend and embedded MCP module tests.
- `cd frontend && npm install && npm run dev`: start the Next.js dev server on port `3000`.
- `cd frontend && npm run lint && npm run build`: run frontend checks and production build.

## Coding Style & Naming Conventions
Format Go code with `gofmt`; keep package names lowercase and exported symbols in `PascalCase`. Preserve the backend layering (`handler -> service -> repository`). Frontend formatting is enforced by ESLint + Prettier in `frontend/.eslintrc.js` and `frontend/.prettierrc`: 2-space indentation, semicolons, single quotes, and 100-character lines. Name React components in `PascalCase`, hooks as `useX.ts`, and keep route files in `src/app/**/page.tsx`.

## Testing Guidelines
Place Go tests beside the code as `*_test.go`. Existing tests include integration-style cases for PDFs, Feishu alerts, and MCP calls; new tests should avoid hard-coded paths, real webhooks, or always-on network dependencies. Gate external integrations behind env vars and skip them in short mode. For MCP client changes, verify against a local server at `http://localhost:8080/mcp`.

## Commit & Pull Request Guidelines
Recent history favors brief, imperative subjects in Chinese (for example, `修复表乱码问题`), with occasional Conventional Commit prefixes such as `chore:`. Keep commits focused; use `type: summary` when it improves clarity. PRs should name the affected area (`backend`, `frontend`, or `mcpserver`), describe config or schema changes, include the commands you ran, and attach screenshots for UI work.

## Security & Configuration Tips
Never commit populated secrets. Start from `backend/config.example.yaml`, keep local overrides in `backend/.env` or `frontend/.env.local`, and sanitize `mcpserver/config.yaml` before sharing changes.
