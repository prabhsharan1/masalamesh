.PHONY: sync-corpus validate-manifests check-phase1 up-cluster down-cluster test test-frontend build-frontend build-peer dev-frontend dev-peer bench graph-index

# Frontend file is the single source of truth; the backend embeds a copy for Docker/Render.
sync-corpus:
	cp frontend/public/data/menu-corpus.json backend/internal/corpus/data/menu-corpus.json

validate-manifests:
	node scripts/validate-manifests.mjs

check-phase1: validate-manifests
	@cmp -s frontend/public/data/menu-corpus.json backend/internal/corpus/data/menu-corpus.json || (echo "corpus drift: run make sync-corpus" && exit 1)
	@test -f docs/GSTACK_REVIEW.md
	@test -f docs/SPEC.md
	@test -f backend/migrations/001_init.sql
	@test -f backend/scripts/lua/token_bucket_and_cache.lua
	@test -f backend/scripts/lua/distinct_ip_promote.lua
	@test -f backend/scripts/lua/lock_release.lua
	@test -f backend/Dockerfile
	@test -f infra/nginx.conf
	@test -f docker-compose.yml
	@echo "PHASE 1 ARTIFACTS PRESENT AND MANIFESTS VALID"

up-cluster:
	docker compose up --build -d

down-cluster:
	docker compose down -v

test:
	cd backend && go test -race -v ./...

test-frontend:
	npm run typecheck --prefix frontend && npm test --prefix frontend

build-frontend:
	npm run build --prefix frontend

build-peer:
	npm run build --prefix peer-nutrition-agent

dev-frontend:
	npm run dev --prefix frontend

dev-peer:
	npm run dev --prefix peer-nutrition-agent

bench:
	cd backend && go test -bench=. -benchmem ./...

graph-index:
	codebase-memory-mcp cli index_repository '{"repo_path":"."}'
