# Go Startup Flow (Mermaid)

```mermaid
flowchart TD
  A["cmd/api/main.go"] --> B["config.Load()"]:::config
  B --> C["logging.New()"]:::infra
  C --> D["database.NewPostgres()"]:::infra
  D --> E["migrate.Apply()"]:::infra
  E --> F["items, shelves, auth: NewPostgresRepository"]:::domain
  F --> I["Services: auth, items, shelves, catalog"]:::domain
  I --> J["transporthttp.NewRouter"]:::transport
  J --> K["http.Server setup"]:::transport
  K --> L["go srv.ListenAndServe()"]:::transport
  K --> M["&lt;-ctx.Done() wait for signal"]:::infra
  M --> N["Graceful shutdown (srv.Shutdown)"]:::infra

  classDef config fill:#d4f1ff,stroke:#1f6aa5,color:#000;
  classDef infra fill:#f4f4f4,stroke:#555,color:#000;
  classDef domain fill:#fff0d6,stroke:#b36b00,color:#000;
  classDef transport fill:#e7ffe6,stroke:#2a8c41,color:#000;
```

## Diagram Notes

- `config.Load()` gathers environment-driven settings (ports, OAuth config, CORS).
- `logging.New()` builds the global `slog.Logger` instance used across packages.
- The API initializes Postgres, runs Goose migrations, and wires `items`/`shelves` repositories.
- Domain services (`items`, `shelves`, `catalog`) encapsulate validation and business logic; they are injected into HTTP handlers.
- `transporthttp.NewRouter` in `internal/http` composes middleware, auth, session handlers, and API endpoints. The UI container serves static assets.
- The HTTP server runs `ListenAndServe` in a goroutine; the main goroutine blocks on the signal-aware context and then calls `srv.Shutdown` with a timeout to drain connections gracefully.
