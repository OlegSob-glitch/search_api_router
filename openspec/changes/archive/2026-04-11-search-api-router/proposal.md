name: search-api-router
description: Go-based unified search API gateway that routes queries to Tavily, Exa, Brave, and Context7 with token management, caching, and web panel
status: proposed
created: 2025-01-XX
owner: user

# Change Proposal: search-api-router

## Summary

A personal AI search aggregator built on Go that provides a unified interface for AI agents to query multiple search services (Tavily, Exa, Brave Search, Context7) while managing free tier limits, caching responses, and providing a web management panel for humans.

## Motivation

- Maximize free tier usage across multiple search providers
- Provide unified MCP/SSE interface for AI agents
- Cache responses to reduce API consumption
- Enable human oversight via web panel

## Scope

### In Scope
- Unified HTTP interface with tool-based API (@tavily, @exa, @brave, @context7, @read_cache)
- Per-service token management with rotation based on remaining quota
- SQLite-based caching with 3-month retention
- Web panel (Services/Cache/Metrics tabs) on same port via path routing
- Single auth token for web panel
- 15-day metrics retention
- Docker containerization

### Out of Scope
- User authentication system (single panel token only)
- Multi-user support
- Paid tier management
- External database (SQLite only)

## Success Criteria

1. AI agents can call @tavily, @exa, @brave, @context7 via MCP protocol
2. System automatically rotates to token with most remaining quota
3. Cache is checked before making API calls
4. Human users can manage tokens via web panel
5. Cache viewer shows url, header, snippet, content, expiry
6. Metrics show request count, limit consumption, cache hits over 15 days
7. All runs in single Docker container