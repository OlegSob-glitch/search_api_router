# Search API Router - Implementation Tasks

## Phase 1: Project Setup
- [x] 1.1 Initialize Go module with `go mod init search-api-router`
- [x] 1.2 Add dependencies (gorilla/mux, mattn/go-sqlite3, etc.)
- [x] 1.3 Create project structure (cmd/, internal/, pkg/)
- [x] 1.4 Create config.yaml with service configurations
- [x] 1.5 Implement configuration loading

## Phase 2: Database Layer
- [x] 2.1 Define SQLite schema (cache, tokens, metrics, config, panel_auth tables)
- [x] 2.2 Create database migration system
- [x] 2.3 Implement CRUD operations for tokens
- [x] 2.4 Implement cache operations with keyword indexing
- [x] 2.5 Implement metrics recording

## Phase 3: Service Handlers
- [x] 3.1 Define Service interface with Search(query) method
- [x] 3.2 Implement Tavily handler (HTTP client, response parsing)
- [x] 3.3 Implement Exa handler
- [x] 3.4 Implement Brave handler
- [x] 3.5 Implement Context7 handler
- [x] 3.6 Create unified Response type (preserve raw service response)

## Phase 4: Router Logic
- [x] 4.1 Implement token rotation (select token with most remaining quota)
- [x] 4.2 Implement quota checking and enforcement
- [x] 4.3 Implement error handling with alternatives
- [x] 4.4 Add retry logic with exponential backoff
- [x] 4.5 Implement rate limiting

## Phase 5: Cache Layer
- [x] 5.1 Implement keyword extraction from queries
- [x] 5.2 Implement cache lookup before API calls
- [x] 5.3 Implement cache write after API responses
- [x] 5.4 Implement access count tracking (sort by frequency)
- [x] 5.5 Implement 3-month expiry with cleanup job
- [x] 5.6 Implement `@read_cache` tool handler

## Phase 6: MCP/SSE Interface
- [x] 6.1 Define MCP tools: @tavily, @exa, @brave, @context7, @read_cache
- [x] 6.2 Implement tool definitions with descriptions
- [x] 6.3 Implement request parsing (tool name + query extraction)
- [x] 6.4 Implement response formatting
- [x] 6.5 Add SSE endpoint for streaming responses

## Phase 7: Web Panel
- [x] 7.1 Implement panel auth (single token, generated on first run)
- [x] 7.2 Create Services tab UI (token management: add/edit/delete)
- [x] 7.3 Create Cache tab UI (view entries, delete individual)
- [x] 7.4 Create Metrics tab UI (charts: requests, limits, cache hits, queue depth)
- [x] 7.5 Implement token generation and validation

## Phase 8: Operations
- [x] 8.1 Implement health check endpoint
- [x] 8.2 Implement metrics aggregation (hourly)
- [x] 8.3 Implement daily purge job (15-day retention)
- [x] 8.4 Implement thread pool (max 20 threads)
- [x] 8.5 Implement request queue (100 overflow)
- [x] 8.6 Add structured logging

## Phase 9: Docker
- [x] 9.1 Create Dockerfile (single container)
- [x] 9.2 Create docker-compose.yml for local dev
- [x] 9.3 Create .dockerignore
- [x] 9.4 Document environment variables

## Phase 10: Testing & Documentation
- [x] 10.1 Write unit tests for core components
- [x] 10.2 Add API documentation (OpenAPI/Swagger)
- [x] 10.3 Create README with setup instructions

## Task Dependencies

```
Phase 1 (Setup)
    │
    ▼
Phase 2 (Database) ──────────────────────────┐
    │                                        │
    ▼                                        │
Phase 3 (Service Handlers)                    │
    │                                        │
    ▼                                        │
Phase 4 (Router) ────────────────────────────┤
    │                                        │
    ▼                                        │
Phase 5 (Cache) ─────────────────────────────┤
    │                                        │
    ▼                                        │
Phase 6 (MCP Interface)                       │
    │                                        │
    ▼                                        │
Phase 7 (Web Panel) ─────────────────────────┤
    │                                        │
    ▼                                        │
Phase 8 (Operations) ─────────────────────────┘
    │
    ▼
Phase 9 (Docker)
    │
    ▼
Phase 10 (Tests)
```

## Verification Checklist

After implementation, verify:
- [ ] AI agents can call @tavily, @exa, @brave, @context7 via MCP protocol
- [ ] System rotates to token with most remaining quota
- [ ] Cache is checked before making API calls
- [ ] Cache returns url, header, snippet, content, expiry
- [ ] Human users can manage tokens via web panel
- [ ] Metrics show request count, limit consumption, cache hits over 15 days
- [ ] All runs in single Docker container
- [ ] Token exhaustion returns error with alternative suggestions