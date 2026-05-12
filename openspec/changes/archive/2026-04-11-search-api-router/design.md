# Search API Router - Design

## System Architecture

```
┌─────────────────────────────────────────────────────────────────────────┐
│                         Search API Router                               │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                         │
│  AI Agents ────────────► ┌─────────────┐     ┌────────────────────┐    │
│  (MCP/SSE tools)        │   Parser    │────►│      Router        │    │
│                          └─────────────┘     │  ┌────┬────┬────┐  │    │
│                                            │  │Tavily│Exa │Brave│ │    │
│  Human Users ──────────► ┌─────────────┐   │  └────┴────┴────┘  │    │
│  (Web Panel /panel/*)  │   Web       │   │  ┌───────────────┐  │    │
│                          │   Panel     │   │  │   Context7    │  │    │
│                          └─────────────┘   │  └───────────────┘  │    │
│                                              └────────────────────┘    │
│                                                        │               │
│                                                        ▼               │
│                         ┌─────────────────────────────────────────┐    │
│                         │              SQLite Database             │    │
│                         │  ┌─────────┐ ┌──────────┐ ┌───────────┐ │    │
│                         │  │ Cache   │ │ Metrics  │ │   Config  │ │    │
│                         │  └─────────┘ └──────────┘ └───────────┘ │    │
│                         └─────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────────────┘
```

## Components

### 1. HTTP Server (Single Port)
- Port: 8080 (configurable)
- Routes:
  - `/tools/*` - MCP/SSE interface for AI agents
  - `/panel/*` - Web panel for humans
  - `/api/*` - Internal APIs

### 2. Service Handlers

| Service | Purpose | API Base | Default Limit |
|---------|---------|----------|---------------|
| Tavily | General web search | https://api.tavily.com | 1000/month |
| Exa | General web search | https://api.exa.ai | 1000/month |
| Brave | General web search | https://api.search.brave.com | 1000/month |
| Context7 | Documentation search | https://context7.com | 1000/month |

Each handler:
- Transforms unified request → service-specific format
- Adds authentication headers
- Handles service-specific errors
- Returns raw response (no transformation)

### 3. Router Logic

**Token Rotation**: Select token with most remaining quota (monthly_limit - used_this_month)

**Error Handling**: When all tokens exhausted for a service:
```json
{
  "error": "tokens_exhausted",
  "service": "tavily",
  "message": "All Tavily tokens exhausted for this month",
  "alternatives": ["@exa", "@brave", "@context7"]
}
```

### 4. Cache Layer

**Lookup**: Keyword-based search (2-3 keywords from query)

**Stored Data per Entry**:
- url
- header (title)
- snippet (description)
- content (full response as-is)
- source (tavily/exa/brave/context7)
- keywords (for indexing)
- access_count (for sorting by frequency)
- created_at
- expires_at (3 months from creation)

**Retention**: 3 months, then auto-delete

### 5. Web Panel

**Authentication**: Single token, generated on first run, stored hashed in DB

**Tabs**:
- Services: Token management (add/edit/delete tokens, view health/usage)
- Cache: View cached entries, delete individual entries
- Metrics: 15-day graphs (requests, limits, cache hits, queue depth)

### 6. Operations

**Thread Pool**: Max 20 threads, 100 overflow queue, 30s timeout

**Metrics Retention**: 15 days, aggregated hourly, daily purge job

## Database Schema

```sql
CREATE TABLE tokens (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    service TEXT NOT NULL CHECK(service IN ('tavily', 'exa', 'brave', 'context7')),
    token TEXT NOT NULL,
    monthly_limit INTEGER DEFAULT 1000,
    used_this_month INTEGER DEFAULT 0,
    last_used DATETIME,
    is_active BOOLEAN DEFAULT TRUE,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE cache (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    url TEXT NOT NULL,
    header TEXT,
    snippet TEXT,
    content TEXT,
    source TEXT NOT NULL,
    keywords TEXT,
    access_count INTEGER DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    expires_at DATETIME NOT NULL
);

CREATE TABLE metrics (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
    service TEXT,
    token_id INTEGER,
    request_count INTEGER DEFAULT 0,
    cache_hit BOOLEAN DEFAULT FALSE,
    response_time_ms INTEGER,
    error TEXT
);

CREATE TABLE config (
    key TEXT PRIMARY KEY,
    value TEXT
);

CREATE TABLE panel_auth (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    token_hash TEXT NOT NULL UNIQUE,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

## File Structure

```
search-api-router/
├── cmd/
│   └── server/
│       └── main.go
├── internal/
│   ├── config/
│   │   └── config.go
│   ├── database/
│   │   ├── database.go
│   │   └── migrations.go
│   ├── handlers/
│   │   ├── tavily.go
│   │   ├── exa.go
│   │   ├── brave.go
│   │   └── context7.go
│   ├── router/
│   │   ├── router.go
│   │   └── token_rotation.go
│   ├── cache/
│   │   └── cache.go
│   ├── panel/
│   │   └── panel.go
│   └── metrics/
│       └── metrics.go
├── pkg/
│   └── models/
│       ├── token.go
│       ├── cache.go
│       └── response.go
├── web/
│   └── templates/
│       ├── base.html
│       ├── services.html
│       ├── cache.html
│       └── metrics.html
├── config.yaml
├── Dockerfile
├── docker-compose.yml
├── go.mod
├── go.sum
└── README.md
```

## Configuration (config.yaml)

```yaml
server:
  host: "0.0.0.0"
  port: 8080
  max_threads: 20
  queue_size: 100

database:
  path: "./data/search_router.db"

cache:
  retention_months: 3
  keyword_count: 3

metrics:
  retention_days: 15

services:
  tavily:
    default_limit: 1000
    api_base: "https://api.tavily.com"
  exa:
    default_limit: 1000
    api_base: "https://api.exa.ai"
  brave:
    default_limit: 1000
    api_base: "https://api.search.brave.com"
  context7:
    default_limit: 1000
    api_base: "https://context7.com"
```

## Design Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Token Rotation | Most remaining quota first | Maximizes usage before exhaustion |
| Cache Lookup | Keyword-based (2-3 keywords) | Fast indexed lookups, balanced precision |
| Cache Storage | Full response as-is | Preserve original data for agents |
| Error Response | Include alternatives | Help agents find alternative services |
| Thread Pool | Max 20, queue 100 | Handle concurrent requests without overload |
| Single Port | Path-based routing | Simpler deployment, single endpoint |