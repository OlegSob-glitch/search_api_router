# Search API Router

A Go-based unified search API gateway that routes queries to Tavily, Exa, Brave, and Context7 with token management, caching, and a web management panel.

## Features

- **Unified Interface**: Single endpoint for multiple search services
- **Token Management**: Automatic rotation to tokens with most remaining quota
- **Caching**: Hybrid cache (exact match + keyword fallback) with 3-month retention, auto-refresh on hit
- **Web Panel**: Manage tokens, view cache, and monitor metrics
- **MCP Protocol**: Model Context Protocol support for AI agents
- **Dockerized**: Single container deployment (Docker-only deployment)

## Deployment

**This service is designed to be deployed exclusively via Docker.** The production deployment requires building and running the Docker container.

### Docker Deployment (Production)

```bash
# Build and run the container
docker-compose up -d --build

# Access the service
curl http://localhost:8080/health

# View logs
docker-compose logs -f

# Stop the service
docker-compose down
```

### Local Development (Development Only)

For local development and testing without Docker:

```bash
# Install dependencies
go mod download

# Run the server
go run cmd/server/main.go
```

> **Note:** Production deployment should only use Docker. Local development mode is for testing and debugging purposes only.

## Configuration

Create a `config.yaml` file:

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

## API Endpoints

### Health Check
```
GET /health
```

### MCP Tool Calls
```
POST /tools
Content-Type: application/json

{
  "name": "@tavily",
  "arguments": {
    "query": "your search query"
  }
}
```

### SSE Streaming
```
POST /tools/sse
```

### Web Panel
- `/panel/login` - Login page
- `/panel/services` - Token management
- `/panel/cache` - Cache viewer
- `/panel/metrics` - Usage metrics

## Caching Behavior

### Hybrid Caching Strategy

The router uses a two-tier caching approach:

1. **Exact Match (Priority 1)**: Checks for identical query + service combination
   - Fastest lookup using indexed `exact_query` column
   - 100% accurate match

2. **Keyword Match (Priority 2)**: Falls back to keyword-based matching
   - Extracts 3 keywords from query (stop words removed)
   - Matches entries containing any of the keywords
   - Allows flexible query variations

### Cache Hit Behavior

On cache hit:
- `access_count` is incremented
- `expires_at` is extended by `retention_months` (default: 3 months)
- Cached results are returned immediately

### Cache Cleanup

- Expired entries are automatically deleted by a daily background job
- Manual deletion available via web panel

## Available Tools

| Tool | Description |
|------|-------------|
| `@tavily` | General web search with content extraction |
| `@exa` | Neural search with semantic understanding |
| `@brave` | Fast, privacy-focused search |
| `@context7` | Code and documentation search (uses Context7 API v2) |
| `@read_cache` | Search local cache for results |

## Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `SERVER_HOST` | Server bind address | `0.0.0.0` |
| `SERVER_PORT` | Server port | `8080` |
| `DATABASE_PATH` | SQLite database path | `./data/search_router.db` |

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    Search API Router                     │
├─────────────────────────────────────────────────────────┤
│  AI Agents ──► MCP/SSE Interface ──► Router ──► Services│
│  Web Panel ──► HTTP Interface  ──► Panel Handler       │
│                                              │          │
│  ┌──────────────────────────────────────────┴──┐       │
│  │              SQLite Database                 │       │
│  │  • Tokens  • Cache  • Metrics  • Config     │       │
│  └─────────────────────────────────────────────┘       │
└─────────────────────────────────────────────────────────┘
```

## License

MIT
