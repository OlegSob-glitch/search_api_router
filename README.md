# Search API Router

Единый прокси-шлюз для поисковых API (Tavily, Exa, Brave, Context7). Управляет токенами, кэширует результаты, маршрутизирует запросы и предоставляет веб-панель для мониторинга.

**Зачем:** один эндпоинт для всех поисковиков, автоматическая ротация токенов, фоллбэк при лимитах, кэш дубликатов.

---

## 1. Что и как

| Компонент | Описание |
|-----------|----------|
| **Роутер** | Принимает запросы через MCP-протокол или SSE, выбирает токен с наибольшим остатком лимита, отправляет запрос в соответствующий API |
| **Фоллбэк** | При HTTP 429 / 402 / 403 автоматически переключается на следующий токен. Ежедневный джоб проверяет заблокированные токены |
| **Кэш** | Точное совпадение + keyword-фоллбэк (все ключевые слова должны совпасть). TTL — 3 месяца, продлевается при каждом хите |
| **Веб-панель** | `/panel/login` — управление токенами, кэшем, метриками, настройками rate-limit |
| **Хранилище** | SQLite, все данные в `data/` |

```
Agent ──► GET/POST /sse ──► Router ──► Tavily / Exa / Brave / Context7
                               │
                      ┌────────┴────────┐
                      │   SQLite DB     │
                      │ tokens|cache|metrics │
                      └─────────────────┘
```

---

## 2. Запуск

### Через Docker (рекомендуется)

```bash
git clone <repo>
cd search_api_router
docker-compose up -d --build
```

Сервис доступен на `http://localhost:8088` (маппинг в `docker-compose.yml`).

### Проверка

```bash
curl http://localhost:8088/health
```

### Логи и остановка

```bash
docker-compose logs -f
docker-compose down
```

### Конфигурация

Файл [`config.yaml`](config.yaml:1) уже в репозитории. При необходимости переопределите, перезаписав его или смонтировав свой:

```yaml
server:
  host: "0.0.0.0"
  port: 8080
database:
  path: "./data/search_router.db"
cache:
  retention_months: 3
  keyword_count: 3
services:
  tavily:  { default_limit: 1000, api_base: "https://api.tavily.com" }
  exa:     { default_limit: 1000, api_base: "https://api.exa.ai" }
  brave:   { default_limit: 1000, api_base: "https://api.search.brave.com" }
  context7:{ default_limit: 1000, api_base: "https://context7.com" }
```

---

## 3. Подключение к агенту

### MCP Streamable HTTP (рекомендуется)

Укажите в настройках MCP-клиента:

```json
{
  "url": "http://your-server:8080/sse",
  "type": "streamable-http"
}
```

Один эндпоинт `/sse` обслуживает оба направления:
- **GET** — устанавливает SSE-соединение
- **POST** — принимает JSON-RPC запросы (tools/call, tools/list, initialize)

### Пример JSON-RPC вызова

```bash
curl -X POST http://your-server:8080/sse \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/call",
    "params": {
      "name": "@tavily",
      "arguments": { "query": "your search query" }
    }
  }'
```

### Доступные инструменты

| Инструмент | Описание |
|------------|----------|
| `@tavily` | Общий веб-поиск с извлечением контента |
| `@exa` | Семантический/neural-поиск |
| `@brave` | Быстрый поиск |
| `@context7` | Поиск по документации и коду |
| `@read_cache` | Поиск по локальному кэшу |

Пример ответа:

```json
{
  "results": [
    { "title": "...", "url": "...", "snippet": "...", "content": "..." }
  ]
}
```

---

## 4. Безопасность

| Мера | Статус |
|------|--------|
| Токены API хранятся в БД, не в коде | ✅ |
| Панель защищена SHA-256 токеном + сессиями | ✅ |
| Rate-limit на логин (5 попыток/мин/IP) | ✅ |
| Cookies с `SameSite=Strict`, `HttpOnly` | ✅ |

### Рекомендации

1. **Не коммитьте `data/`** — в БД лежат API-ключи. Файл `.gitignore` уже исключает `data/*.db`.
2. **Смените токен панели** после первого запуска — он генерируется автоматически и показывается один раз.
3. **Защитите порт панели** — используйте обратный прокси (nginx/Caddy) с TLS, если панель доступна из сети.
4. **Репозиторий** — содержимое кода безопасно для публичного GitHub (нет хардкода секретов). Данные БД и `config.yaml` с реальными ключами — нет.
5. **Окружение** — в продакшене маппите порт не на `0.0.0.0`, а через прокси с аутентификацией.
