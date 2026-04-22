# Search API Router

A Go-based unified search API gateway that routes queries to Tavily, Exa, Brave, and Context7 with token management, caching, and a web management panel.

## Features

- **Unified Interface**: Single endpoint for multiple search services
- **Token Management**: Automatic rotation to tokens with most remaining quota
- **Rate Limit Handling**: Automatic detection and fallback on rate limits/quota exhaustion
- **Token Fallback**: Seamless retry with alternative tokens when one fails
- **Health Status Tracking**: Monitors token health (active, rate_limit, free_limit_out)
- **Caching**: Hybrid cache (exact match + keyword fallback) with 3-month retention, auto-refresh on hit
- **Web Panel**: Manage tokens, view cache, monitor metrics, and configure rate limits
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
- `/panel/settings` - Rate limit configuration

## Rate Limit Handling

### Automatic Token Fallback

When a token encounters a rate limit or quota exhaustion error, the router automatically:

1. **Detects the error type**:
   - HTTP 429 (Too Many Requests) → Rate limit
   - HTTP 402/403 with quota message → Quota exhausted

2. **Updates token health status**:
   - Rate limit → `rate_limit`
   - Quota exhausted → `free_limit_out`

3. **Retries with alternative token**: Automatically selects another active token from the same service

4. **Returns structured error**: If all tokens fail, returns detailed error with retry guidance

### Health Status States

| Status | Description | Token Selection |
|--------|-------------|-----------------|
| `untested` | New token, not yet validated | Included |
| `active` | Token is working normally | Included (preferred) |
| `rate_limit` | Hit rate limit (429 error) | Excluded until recovery |
| `free_limit_out` | Monthly quota exhausted (402/403) | Excluded until recovery |

### Health Status Transitions

```
untested ──► active (on successful request)
active ──► rate_limit (on 429 error)
active ──► free_limit_out (on 402/403 quota error)
rate_limit ──► active (on successful recovery check)
free_limit_out ──► active (on successful recovery check)
```

### Daily Recovery Check

A background job runs every 24 hours to:
- Find tokens with `rate_limit` or `free_limit_out` status
- Send a test request to each token
- Update status to `active` if the request succeeds
- Keep status unchanged if the request fails

### Error Response Formats

#### Rate Limit Error (All Tokens Rate Limited)

```json
{
  "error": {
    "message": "All tokens for service 'tavily' are rate limited. Retry after: 2024-01-15T10:30:00Z",
    "type": "rate_limit",
    "retry_after": "2024-01-15T10:30:00Z",
    "service": "tavily"
  }
}
```

#### Quota Exhausted Error (All Tokens Out of Quota)

```json
{
  "error": {
    "message": "All tokens for service 'tavily' have exhausted their monthly quota. Please add new tokens or wait for quota reset.",
    "type": "quota_exhausted",
    "service": "tavily"
  }
}
```

#### General Error

```json
{
  "error": {
    "message": "Error message here",
    "status": 500
  }
}
```

## Settings Page Configuration

Access the settings page at `/panel/settings` to configure rate limits for each service:

| Field | Description | Default | Valid Values |
|-------|-------------|---------|--------------|
| `requests_per_second` | Rate limit for token bucket | Varies by service | > 0 |
| `requests_per_month` | Monthly quota limit | 1000 | > 0 |
| `burst_size` | Maximum burst size | Varies by service | > 0 |
| `recovery_check_interval_hours` | Hours between recovery checks | 24 | > 0 |

### Default Service Configurations

| Service | Requests/Second | Requests/Month | Burst Size |
|---------|-----------------|----------------|------------|
| Tavily | 3 | 1000 | 3 |
| Exa | 10 | 1000 | 10 |
| Brave | 10 | 1000 | 10 |
| Context7 | 5 | 1000 | 5 |

## Troubleshooting

### Rate Limit Issues

**Problem**: Receiving "rate limited" errors frequently

**Solutions**:
1. Add more tokens for the affected service
2. Increase `requests_per_second` in settings (if API allows)
3. Review token health status on `/panel/services`
4. Check `Retry-After` header in error responses

**Problem**: Token stuck in `rate_limit` status

**Solutions**:
1. Wait for daily recovery check (runs every 24 hours)
2. Manually test the token from the services page
3. Check API provider's rate limit documentation

### Quota Exhaustion Issues

**Problem**: Receiving "quota exhausted" errors

**Solutions**:
1. Add new tokens with available quota
2. Contact API provider to increase quota
3. Switch to a different service temporarily
4. Monitor usage on `/panel/metrics`

**Problem**: Token stuck in `free_limit_out` status

**Solutions**:
1. Wait for monthly quota reset
2. Add new tokens immediately
3. Daily recovery check will attempt to restore status

### Token Fallback Not Working

**Problem**: Errors continue even with multiple tokens

**Solutions**:
1. Ensure multiple tokens are configured for the service
2. Check that tokens have different health statuses
3. Review logs for specific error messages
4. Verify API keys are valid and active

### General Issues

**Problem**: Service not responding

**Solutions**:
1. Check container logs: `docker-compose logs -f`
2. Verify database connectivity
3. Check network connectivity to API providers
4. Restart container: `docker-compose restart`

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
