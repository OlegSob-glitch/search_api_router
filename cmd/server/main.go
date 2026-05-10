package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/mux"

	"search-api-router/internal/cache"
	"search-api-router/internal/config"
	"search-api-router/internal/database"
	"search-api-router/internal/handlers"
	"search-api-router/internal/metrics"
	"search-api-router/internal/panel"
	"search-api-router/internal/router"
)

type Server struct {
	config      *config.Config
	db          *database.DB
	router      *router.Router
	cache       *cache.CacheService
	metrics     *metrics.MetricsService
	panel       *panel.PanelService
	auth        *panel.AuthService
	mcp         *router.MCPServer
	rateLimiter *router.RateLimiter
	httpServer  *http.Server
	wg          sync.WaitGroup
}

func main() {
	// Load configuration
	cfg, err := config.Load("config.yaml")
	if err != nil {
		log.Printf("Warning: Could not load config.yaml: %v. Using defaults.", err)
		cfg = config.DefaultConfig()
	}

	// Create server
	srv, err := NewServer(cfg)
	if err != nil {
		log.Fatalf("Failed to create server: %v", err)
	}

	// Start server
	if err := srv.Start(); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func NewServer(cfg *config.Config) (*Server, error) {
	// Open database
	db, err := database.New(cfg.Database.Path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Run migrations
	if err := database.MigrateUp(db.DB); err != nil {
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}

	// Create repositories
	tokenRepo := database.NewTokenRepository(db.DB)
	cacheRepo := database.NewCacheRepository(db.DB)
	metricsRepo := database.NewMetricsRepository(db.DB)

	// Create services
	cacheService := cache.NewCacheService(cacheRepo, cfg.Cache.KeywordCount, cfg.Cache.RetentionMonths)
	metricsService := metrics.NewMetricsService(metricsRepo, cfg.Metrics.RetentionDays)

	// Create router
	r := router.NewRouter(tokenRepo, cacheRepo, metricsRepo)

	// Register service handlers
	r.SetService("tavily", handlers.NewTavilyHandler(cfg.Services.Tavily.APIBase))
	r.SetService("exa", handlers.NewExaHandler(cfg.Services.Exa.APIBase))
	r.SetService("brave", handlers.NewBraveHandler(cfg.Services.Brave.APIBase))
	r.SetService("context7", handlers.NewContext7Handler(cfg.Services.Context7.APIBase))

	// Create rate limiter
	rateLimiter := router.NewRateLimiter()
	rateLimiter.SetRate("tavily", float64(cfg.Services.Tavily.DefaultLimit)/30/24/3600) // Convert monthly to per-second
	rateLimiter.SetRate("exa", float64(cfg.Services.Exa.DefaultLimit)/30/24/3600)
	rateLimiter.SetRate("brave", float64(cfg.Services.Brave.DefaultLimit)/30/24/3600)
	rateLimiter.SetRate("context7", float64(cfg.Services.Context7.DefaultLimit)/30/24/3600)

	// Create MCP server
	mcp := router.NewMCPServer(r, cacheService)

	// Create service config repository
	serviceConfigRepo := router.NewServiceConfigRepository(db.DB)

	// Create auth service and panel
	authService := panel.NewAuthService(db.DB)
	panelService := panel.NewPanelService(authService, tokenRepo, cacheRepo, metricsRepo, serviceConfigRepo)

	// Panel token will be generated on first visit to /panel/login or /panel/token-display

	return &Server{
		config:      cfg,
		db:          db,
		router:      r,
		cache:       cacheService,
		metrics:     metricsService,
		panel:       panelService,
		auth:        authService,
		mcp:         mcp,
		rateLimiter: rateLimiter,
	}, nil
}

func (s *Server) Start() error {
	// Create router
	r := mux.NewRouter()

	// Health check endpoint
	r.HandleFunc("/health", s.handleHealth).Methods("GET")

	// MCP endpoints - support both SSE transport and Streamable HTTP
	// Single endpoint handles both GET (SSE stream) and POST (JSON-RPC messages)
	// This allows Roo to use the same URL for both connection and messages
	r.HandleFunc("/sse", s.mcp.HandleSSE).Methods("GET", "POST")
	// Also keep /message for backward compatibility with old SSE transport
	r.HandleFunc("/message", s.mcp.HandleHTTP).Methods("POST")

	// Root redirect to panel login
	r.HandleFunc("/", s.handleRoot).Methods("GET")

	// Panel login endpoint (no session required)
	r.HandleFunc("/panel/login", s.panel.HandleLogin)

	// Panel endpoints (session-protected)
	r.HandleFunc("/panel/services", s.panel.SessionMiddleware(s.panel.HandleServices))
	r.HandleFunc("/panel/cache", s.panel.SessionMiddleware(s.panel.HandleCache))
	r.HandleFunc("/panel/metrics", s.panel.SessionMiddleware(s.panel.HandleMetrics))
	r.HandleFunc("/panel/settings", s.panel.SessionMiddleware(s.panel.HandleSettings))
	r.HandleFunc("/panel/logout", s.panel.HandleLogout)

	// API endpoints (session-protected)
	r.HandleFunc("/api/tokens", s.panel.SessionMiddleware(s.panel.HandleAPI))
	r.HandleFunc("/api/tokens/delete", s.panel.SessionMiddleware(s.panel.HandleAPI))
	r.HandleFunc("/api/tokens/hard-delete", s.panel.SessionMiddleware(s.panel.HandleAPI))
	r.HandleFunc("/api/tokens/health", s.panel.SessionMiddleware(s.panel.HandleAPI))
	r.HandleFunc("/api/cache/delete", s.panel.SessionMiddleware(s.panel.HandleAPI))
	r.HandleFunc("/api/cache/results/{id}", s.panel.SessionMiddleware(s.panel.HandleAPI))

	// Static files
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", http.FileServer(http.Dir("web"))))

	// Create HTTP server
	s.httpServer = &http.Server{
		Addr:         fmt.Sprintf("%s:%d", s.config.Server.Host, s.config.Server.Port),
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start background jobs
	s.startBackgroundJobs()

	// Start server in goroutine
	go func() {
		log.Printf("Server starting on %s:%d", s.config.Server.Host, s.config.Server.Port)
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		return fmt.Errorf("server shutdown error: %w", err)
	}

	// Close database
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("database close error: %w", err)
	}

	// Close rate limiter
	s.rateLimiter.Close()

	log.Println("Server stopped")
	return nil
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/panel/login", http.StatusSeeOther)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	health := map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}

	// Check database connection
	if err := s.db.Ping(); err != nil {
		health["status"] = "degraded"
		health["database"] = "unavailable"
	} else {
		health["database"] = "ok"
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}

func (s *Server) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get token from header or query param
		token := r.Header.Get("Authorization")
		if token == "" {
			token = r.URL.Query().Get("token")
		}

		// Remove "Bearer " prefix if present
		token = strings.TrimPrefix(token, "Bearer ")

		if !s.auth.ValidateToken(token) {
			http.Redirect(w, r, "/panel/login", http.StatusSeeOther)
			return
		}

		next(w, r)
	}
}

func (s *Server) startBackgroundJobs() {
	// Start metrics purge job
	s.metrics.StartPurgeJob()

	// Start cache cleanup job (daily)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			count, err := s.cache.Cleanup()
			if err != nil {
				log.Printf("Cache cleanup error: %v", err)
			} else {
				log.Printf("Cache cleanup completed: removed %d entries", count)
			}
		}
	}()

	// Start session cleanup job (hourly)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			count, err := s.auth.CleanupExpiredSessions()
			if err != nil {
				log.Printf("Session cleanup error: %v", err)
			} else if count > 0 {
				log.Printf("Session cleanup completed: removed %d expired sessions", count)
			}
		}
	}()
}
