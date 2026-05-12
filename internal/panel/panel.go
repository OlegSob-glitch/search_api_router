package panel

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"search-api-router/internal/database"
	"search-api-router/internal/handlers"
	"search-api-router/internal/router"
	"search-api-router/pkg/models"
)

// CookieName is the session cookie name
const CookieName = "panel_session"

// templateFuncs defines custom template functions
var templateFuncs = template.FuncMap{
	"sub": func(a, b int) int { return a - b },
	"maskToken": func(token string) string {
		if len(token) <= 8 {
			return "••••••••"
		}
		return "••••••••" + token[len(token)-4:]
	},
	"title": strings.Title,
}

// PanelService handles web panel operations
type PanelService struct {
	authService       *AuthService
	tokenRepo         *database.TokenRepository
	cacheRepo         *database.CacheRepository
	metricsRepo       *database.MetricsRepository
	serviceConfigRepo *router.ServiceConfigRepository
	templates         *template.Template
}

// NewPanelService creates a new panel service
func NewPanelService(
	authService *AuthService,
	tokenRepo *database.TokenRepository,
	cacheRepo *database.CacheRepository,
	metricsRepo *database.MetricsRepository,
	serviceConfigRepo *router.ServiceConfigRepository,
) *PanelService {
	templates := template.Must(template.New("").Funcs(templateFuncs).ParseGlob("web/templates/*.html"))

	return &PanelService{
		authService:       authService,
		tokenRepo:         tokenRepo,
		cacheRepo:         cacheRepo,
		metricsRepo:       metricsRepo,
		serviceConfigRepo: serviceConfigRepo,
		templates:         templates,
	}
}

// HandleLogin handles the login page
func (p *PanelService) HandleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		// Check rate limit before processing
		if !p.authService.CheckRateLimit(r) {
			http.Error(w, "Too many login attempts. Please try again later.", http.StatusTooManyRequests)
			return
		}

		token := r.FormValue("token")
		// First-time setup: generate token if no tokens exist
		count, err := p.authService.CountTokens()
		if err != nil {
			http.Error(w, "Failed to check tokens", http.StatusInternalServerError)
			return
		}

		if count == 0 {
			// First-time setup: save the token that was shown in the modal
			// Hash the token and save it, then create session
			if err := p.authService.SaveToken(token); err != nil {
				http.Error(w, "Failed to save token", http.StatusInternalServerError)
				return
			}
			// Create session with the submitted token
			session, err := p.authService.CreateSession(token)
			if err != nil {
				http.Error(w, "Failed to create session", http.StatusInternalServerError)
				return
			}

			// Set session cookie
			http.SetCookie(w, &http.Cookie{
				Name:     CookieName,
				Value:    session.SessionToken,
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				Path:     "/",
				MaxAge:   int(SessionDuration.Seconds()),
			})
			http.Redirect(w, r, "/panel/services", http.StatusSeeOther)
			return
		}

		// Returning user: validate token and create session
		if p.authService.ValidateToken(token) {
			session, err := p.authService.CreateSession(token)
			if err != nil {
				http.Error(w, "Failed to create session", http.StatusInternalServerError)
				return
			}

			// Set session cookie
			http.SetCookie(w, &http.Cookie{
				Name:     CookieName,
				Value:    session.SessionToken,
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				Path:     "/",
				MaxAge:   int(SessionDuration.Seconds()),
			})
			http.Redirect(w, r, "/panel/services", http.StatusSeeOther)
			return
		}
		http.Error(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	// GET request - show appropriate page
	count, err := p.authService.CountTokens()
	if err != nil {
		http.Error(w, "Failed to check tokens", http.StatusInternalServerError)
		return
	}

	if count == 0 {
		// No tokens exist - generate raw token for display in modal (don't save yet)
		token, err := p.authService.GenerateRawToken()
		if err != nil {
			http.Error(w, "Failed to generate token", http.StatusInternalServerError)
			return
		}

		data := struct {
			Token string
		}{
			Token: token,
		}
		p.templates.ExecuteTemplate(w, "login.html", data)
		return
	}

	// Token exists - show login form
	p.templates.ExecuteTemplate(w, "login.html", nil)
}

// HandleTokenDisplay shows the auto-generated token with acknowledgment
func (p *PanelService) HandleTokenDisplay(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		// Process acknowledgment
		http.Redirect(w, r, "/panel/token-acknowledge", http.StatusSeeOther)
		return
	}

	// Generate and store token, return raw token for display
	token, err := p.authService.GenerateToken()
	if err != nil {
		http.Error(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}

	data := struct {
		Token string
	}{
		Token: token,
	}

	p.templates.ExecuteTemplate(w, "token-display.html", data)
}

// HandleTokenAcknowledge processes the token acknowledgment
func (p *PanelService) HandleTokenAcknowledge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/panel/token-display", http.StatusSeeOther)
		return
	}

	// Get the token from form submission
	token := r.FormValue("token")
	if token == "" {
		http.Redirect(w, r, "/panel/token-display", http.StatusSeeOther)
		return
	}

	// Validate the token
	if !p.authService.ValidateToken(token) {
		http.Error(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	// Create session
	session, err := p.authService.CreateSession(token)
	if err != nil {
		http.Error(w, "Failed to create session", http.StatusInternalServerError)
		return
	}

	// Set session cookie
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    session.SessionToken,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Path:     "/",
		MaxAge:   int(SessionDuration.Seconds()),
	})

	http.Redirect(w, r, "/panel/services", http.StatusSeeOther)
}

// HandleLogout clears the session
func (p *PanelService) HandleLogout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(CookieName)
	if err == nil && cookie != nil {
		_ = p.authService.DeleteSession(cookie.Value)
	}

	// Clear the cookie
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Path:     "/",
		MaxAge:   -1,
	})

	http.Redirect(w, r, "/panel/login", http.StatusSeeOther)
}

// SessionMiddleware middleware checks for valid session
func (p *PanelService) SessionMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CookieName)
		session, err := p.authService.ValidateSession(cookie)
		if err != nil || session == nil {
			http.Redirect(w, r, "/panel/login", http.StatusSeeOther)
			return
		}

		// Update activity on each request
		_ = p.authService.UpdateSessionActivity(session.SessionToken)

		next(w, r)
	}
}

// HandleServices handles the services management page
func (p *PanelService) HandleServices(w http.ResponseWriter, r *http.Request) {
	tokens, err := p.tokenRepo.GetAll()
	if err != nil {
		http.Error(w, "Failed to load tokens: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Log token count for debugging
	fmt.Printf("[DEBUG] HandleServices: Retrieved %d tokens from database\n", len(tokens))
	for i, t := range tokens {
		fmt.Printf("[DEBUG] Token %d: ID=%d, Service=%s, IsActive=%v\n", i, t.ID, t.Service, t.IsActive)
	}

	// Group tokens by service
	tavilyTokens := make([]*models.Token, 0)
	exaTokens := make([]*models.Token, 0)
	braveTokens := make([]*models.Token, 0)
	context7Tokens := make([]*models.Token, 0)

	for _, token := range tokens {
		switch token.Service {
		case "tavily":
			tavilyTokens = append(tavilyTokens, token)
		case "exa":
			exaTokens = append(exaTokens, token)
		case "brave":
			braveTokens = append(braveTokens, token)
		case "context7":
			context7Tokens = append(context7Tokens, token)
		default:
			fmt.Printf("[DEBUG] Unknown service: %s for token ID=%d\n", token.Service, token.ID)
		}
	}

	fmt.Printf("[DEBUG] Grouped tokens: Tavily=%d, Exa=%d, Brave=%d, Context7=%d\n",
		len(tavilyTokens), len(exaTokens), len(braveTokens), len(context7Tokens))

	data := struct {
		Title          string
		Page           string
		TavilyTokens   []*models.Token
		ExaTokens      []*models.Token
		BraveTokens    []*models.Token
		Context7Tokens []*models.Token
	}{
		Title:          "Services",
		Page:           "services",
		TavilyTokens:   tavilyTokens,
		ExaTokens:      exaTokens,
		BraveTokens:    braveTokens,
		Context7Tokens: context7Tokens,
	}

	p.templates.ExecuteTemplate(w, "base", data)
}

// HandleCache handles the cache management page
func (p *PanelService) HandleCache(w http.ResponseWriter, r *http.Request) {
	entries, err := p.cacheRepo.GetAll()
	if err != nil {
		fmt.Printf("[DEBUG] HandleCache: Error loading cache: %v\n", err)
		http.Error(w, "Failed to load cache", http.StatusInternalServerError)
		return
	}

	fmt.Printf("[DEBUG] HandleCache: Retrieved %d cache entries from database\n", len(entries))
	for i, e := range entries {
		fmt.Printf("[DEBUG] Cache entry %d: ID=%d, Source=%s, Keywords=%s\n", i, e.ID, e.Source, e.Keywords)
	}

	data := struct {
		Title   string
		Page    string
		Entries []*models.CacheEntry
	}{
		Title:   "Cache",
		Page:    "cache",
		Entries: entries,
	}

	fmt.Printf("[DEBUG] HandleCache: Executing template 'base' with %d entries\n", len(entries))
	p.templates.ExecuteTemplate(w, "base", data)
}

// HandleMetrics handles the metrics page
func (p *PanelService) HandleMetrics(w http.ResponseWriter, r *http.Request) {
	days := 15
	summary, err := p.metricsRepo.GetSummary(days)
	if err != nil {
		http.Error(w, "Failed to load metrics", http.StatusInternalServerError)
		return
	}

	// Get recent request logs
	requestLogs, err := p.metricsRepo.GetRecentRequestLogs(100)
	if err != nil {
		http.Error(w, "Failed to load request logs", http.StatusInternalServerError)
		return
	}

	data := struct {
		Title       string
		Page        string
		Summary     []map[string]interface{}
		RequestLogs []map[string]interface{}
		Days        int
	}{
		Title:       "Metrics",
		Page:        "metrics",
		Summary:     summary,
		RequestLogs: requestLogs,
		Days:        days,
	}

	p.templates.ExecuteTemplate(w, "base", data)
}

// HandleSettings handles the settings page
func (p *PanelService) HandleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		// Save configuration for each service
		services := []string{"tavily", "exa", "brave", "context7"}
		for _, service := range services {
			requestsPerSecond, _ := strconv.ParseFloat(r.FormValue("requests_per_second_"+service), 64)
			requestsPerMonth, _ := strconv.Atoi(r.FormValue("requests_per_month_" + service))
			burstSize, _ := strconv.Atoi(r.FormValue("burst_size_" + service))
			recoveryCheckIntervalHours, _ := strconv.Atoi(r.FormValue("recovery_check_interval_hours_" + service))

			// Validate inputs
			if requestsPerSecond <= 0 || requestsPerMonth <= 0 || burstSize <= 0 || recoveryCheckIntervalHours <= 0 {
				p.renderSettingsWithFlash(w, "Invalid configuration values. All values must be positive numbers.", "error")
				return
			}

			// Update service config
			config := router.ServiceRateLimit{
				RequestsPerSecond:          requestsPerSecond,
				RequestsPerMonth:           requestsPerMonth,
				BurstSize:                  burstSize,
				RecoveryCheckIntervalHours: recoveryCheckIntervalHours,
			}

			// Save to database
			if err := p.serviceConfigRepo.UpdateServiceConfig(service, config); err != nil {
				p.renderSettingsWithFlash(w, fmt.Sprintf("Failed to save configuration for %s: %v", service, err), "error")
				return
			}
		}

		p.renderSettingsWithFlash(w, "Configuration saved successfully!", "success")
		return
	}

	// GET request - show current configuration
	p.renderSettingsWithFlash(w, "", "")
}

// renderSettingsWithFlash renders the settings page with an optional flash message
func (p *PanelService) renderSettingsWithFlash(w http.ResponseWriter, message string, flashType string) {
	// Get current service configs from database
	serviceConfigs, err := p.serviceConfigRepo.GetAllServiceConfigs()
	if err != nil {
		fmt.Printf("[ERROR] Failed to load service configs: %v\n", err)
		// Fall back to defaults
		serviceConfigs = []router.ServiceConfig{
			{Service: "tavily", RequestsPerSecond: 3, RequestsPerMonth: 1000, BurstSize: 3, RecoveryCheckIntervalHours: 24},
			{Service: "exa", RequestsPerSecond: 10, RequestsPerMonth: 1000, BurstSize: 10, RecoveryCheckIntervalHours: 24},
			{Service: "brave", RequestsPerSecond: 10, RequestsPerMonth: 1000, BurstSize: 10, RecoveryCheckIntervalHours: 24},
			{Service: "context7", RequestsPerSecond: 5, RequestsPerMonth: 1000, BurstSize: 5, RecoveryCheckIntervalHours: 24},
		}
	}

	data := struct {
		Title          string
		Page           string
		ServiceConfigs []router.ServiceConfig
		FlashMessage   string
		FlashType      string
	}{
		Title:          "Settings",
		Page:           "settings",
		ServiceConfigs: serviceConfigs,
		FlashMessage:   message,
		FlashType:      flashType,
	}

	p.templates.ExecuteTemplate(w, "base", data)
}

// HandleAPI provides API endpoints for the panel
func (p *PanelService) HandleAPI(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Token management
	if path == "/api/tokens" {
		if r.Method == http.MethodPost {
			p.handleCreateToken(w, r)
			return
		} else if r.Method == http.MethodGet {
			p.handleListTokens(w, r)
			return
		}
	} else if path == "/api/tokens/delete" {
		if r.Method == http.MethodPost {
			p.handleDeleteToken(w, r)
			return
		}
	} else if path == "/api/tokens/hard-delete" {
		if r.Method == http.MethodPost {
			p.handleHardDeleteToken(w, r)
			return
		}
	} else if path == "/api/tokens/health" {
		if r.Method == http.MethodPost {
			p.handleCheckTokenHealth(w, r)
			return
		}
	}

	// Cache management
	if path == "/api/cache/delete" {
		if r.Method == http.MethodPost {
			p.handleDeleteCacheEntry(w, r)
			return
		}
	}

	// Cache results by ID
	if strings.HasPrefix(path, "/api/cache/results/") {
		if r.Method == http.MethodGet {
			p.handleGetCacheResults(w, r, path)
			return
		}
	}

	http.NotFound(w, r)
}

func (p *PanelService) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	service := r.FormValue("service")
	token := r.FormValue("token")
	limitStr := r.FormValue("limit")

	limit := 1000
	if limitStr != "" {
		limit, _ = strconv.Atoi(limitStr)
	}

	newToken := &models.Token{
		Service:       service,
		Token:         token,
		MonthlyLimit:  limit,
		UsedThisMonth: 0,
		IsActive:      true,
		HealthStatus:  models.HealthStatusUntested,
	}

	err := p.tokenRepo.Create(newToken)
	if err != nil {
		http.Error(w, "Failed to create token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "id": strconv.Itoa(newToken.ID)})
}

func (p *PanelService) handleListTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := p.tokenRepo.GetAll()
	if err != nil {
		http.Error(w, "Failed to load tokens", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"tokens": tokens})
}

func (p *PanelService) handleDeleteToken(w http.ResponseWriter, r *http.Request) {
	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid token ID", http.StatusBadRequest)
		return
	}

	err = p.tokenRepo.Delete(id)
	if err != nil {
		http.Error(w, "Failed to delete token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (p *PanelService) handleDeleteCacheEntry(w http.ResponseWriter, r *http.Request) {
	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid cache entry ID", http.StatusBadRequest)
		return
	}

	err = p.cacheRepo.Delete(id)
	if err != nil {
		http.Error(w, "Failed to delete cache entry", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// handleGetCacheResults returns the full cached results for a specific cache entry
func (p *PanelService) handleGetCacheResults(w http.ResponseWriter, r *http.Request, path string) {
	// Extract ID from path: /api/cache/results/{id}
	idStr := strings.TrimPrefix(path, "/api/cache/results/")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid cache entry ID"})
		return
	}

	// Get cache entry from database
	entry, err := p.cacheRepo.GetByID(id)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"error": "Cache entry not found"})
		return
	}

	// Decode results from JSON
	var results []models.SearchResult
	if entry.ResultsJSON != nil {
		if err := json.Unmarshal([]byte(*entry.ResultsJSON), &results); err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to decode cached results"})
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"results": results,
	})
}

// handleCheckTokenHealth checks the health of a token by pinging the service
func (p *PanelService) handleCheckTokenHealth(w http.ResponseWriter, r *http.Request) {
	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid token ID", http.StatusBadRequest)
		return
	}

	// Get token from database
	token, err := p.tokenRepo.GetByID(id)
	if err != nil {
		http.Error(w, "Token not found", http.StatusNotFound)
		return
	}

	// Get the appropriate service handler
	var handler handlers.Service
	switch token.Service {
	case "tavily":
		handler = handlers.NewTavilyHandler("https://api.tavily.com")
	case "exa":
		handler = handlers.NewExaHandler("https://api.exa.ai")
	case "brave":
		handler = handlers.NewBraveHandler("https://api.search.brave.com")
	case "context7":
		handler = handlers.NewContext7Handler("https://context7.com")
	default:
		http.Error(w, "Unknown service", http.StatusBadRequest)
		return
	}

	// Perform health check
	result, err := handler.HealthCheck(token.Token)
	if err != nil {
		// Update token health status to error
		token.HealthStatus = models.HealthStatusError
		_ = p.tokenRepo.Update(token)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "error",
			"error":  err.Error(),
		})
		return
	}

	if !result.Healthy {
		// Update token health status to error
		token.HealthStatus = models.HealthStatusError
		_ = p.tokenRepo.Update(token)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "error",
			"error":  result.Error,
		})
		return
	}

	// Update token health status to active
	// Also increment UsedThisMonth and set LastUsed since health check makes a real API call
	token.HealthStatus = models.HealthStatusActive
	token.UsedThisMonth++
	now := time.Now()
	token.LastUsed = &now
	_ = p.tokenRepo.Update(token)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":          "ok",
		"rate_limit":      result.RateLimit,
		"rate_remaining":  result.RateRemaining,
		"rate_reset":      result.RateReset,
		"used_this_month": token.UsedThisMonth,
	})
}

func (p *PanelService) handleHardDeleteToken(w http.ResponseWriter, r *http.Request) {
	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid token ID", http.StatusBadRequest)
		return
	}

	err = p.tokenRepo.HardDelete(id)
	if err != nil {
		http.Error(w, "Failed to delete token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
