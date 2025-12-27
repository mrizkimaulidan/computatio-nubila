package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Server represents the HTTP server for the student management system.
// It handles routing, graceful shutdown, and server lifecycle management.
type Server struct {
	handler   *Handler     // HTTP handler for processing requests
	logger    *slog.Logger // Structured logger for server operations
	startTime time.Time    // Time when server started (for uptime tracking)
}

// NewServer creates and configures a new HTTP server instance.
// It initializes logging and prepares the server with the provided handler.
// Parameters:
//   - handler: HTTP handler containing application logic and routes
//
// Returns:
//   - *Server: Configured server instance ready to be started
func NewServer(handler *Handler, logger *slog.Logger) *Server {
	server := &Server{
		handler: handler,
		logger:  logger,
	}

	logger.Info("server instance created",
		"component", "http_server",
		"handler_initialized", handler != nil,
	)

	return server
}

// Start begins the HTTP server with graceful shutdown support.
// It sets up routes, starts listening for requests, and handles OS signals
// for graceful termination. The method blocks until shutdown is complete.
func (s *Server) Start() {
	// Record server start time for uptime tracking
	s.startTime = time.Now()

	s.logger.Info("HTTP server initialization starting",
		"component", "http_server",
		"timestamp", s.startTime.Format(time.RFC3339),
		"pid", os.Getpid(),
	)

	// Create router for request handling
	mux := http.NewServeMux()
	s.logger.Info("creating new HTTP request multiplexer",
		"component", "router",
	)

	// Configure all application routes
	s.logger.Info("configuring application routes",
		"component", "router",
		"total_routes", 8, // Count of routes being configured
	)

	// Home route
	mux.HandleFunc("GET /", s.handler.Home)

	// Student management routes
	mux.HandleFunc("GET /students", s.handler.StudentIndex)
	mux.HandleFunc("GET /students/create", s.handler.StudentCreate)
	mux.HandleFunc("POST /students", s.handler.StudentStore)
	mux.HandleFunc("GET /students/{identification_number}/edit", s.handler.StudentEdit)
	mux.HandleFunc("POST /students/{identification_number}", s.handler.DeleteStudentByIdentificationNumber)

	// Lecturer management routes
	mux.HandleFunc("GET /lecturers", s.handler.LecturerIndex)

	// Course management routes
	mux.HandleFunc("GET /courses", s.handler.CourseIndex)

	// Health and monitoring routes
	mux.HandleFunc("GET /health", s.handler.HealthCheck)

	// Log route configuration details
	routeSummary := map[string]string{
		"GET /":                   "Home page",
		"GET /students":           "List all students",
		"GET /students/create":    "Create student form",
		"POST /students":          "Create student submission",
		"GET /students/{id}/edit": "Edit student form",
		"POST /students/{id}":     "Delete student",
		"GET /lecturers":          "List all lecturers",
		"GET /courses":            "List all courses",
		"GET /health":             "Health check endpoint",
	}

	s.logger.Info("application routes configured successfully",
		"component", "router",
		"route_count", len(routeSummary),
		"routes", routeSummary,
		"initialization_duration_ms", time.Since(s.startTime).Milliseconds(),
	)

	// Configure HTTP server with sane defaults
	server := &http.Server{
		Addr:    ":8000",
		Handler: mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	s.logger.Info("HTTP server configuration complete",
		"component", "http_server",
		"listen_address", server.Addr,
		"initialization_phase_duration_ms", time.Since(s.startTime).Milliseconds(),
		"server_readiness", "configured",
	)

	// Start server listener in a separate goroutine
	s.logger.Info("starting HTTP server listener",
		"component", "http_server",
		"listen_address", server.Addr,
		"startup_duration_ms", time.Since(s.startTime).Milliseconds(),
	)

	go func() {
		s.logger.Info("HTTP server accepting connections",
			"component", "http_server",
			"address", server.Addr,
			"protocol", "http",
			"timestamp", time.Now().Format(time.RFC3339),
		)

		// Start serving HTTP requests
		err := server.ListenAndServe()
		if err != nil && err != http.ErrServerClosed {
			s.logger.Error("HTTP server failed to start",
				"component", "http_server",
				"address", server.Addr,
				"error", err,
				"startup_duration_ms", time.Since(s.startTime).Milliseconds(),
				"result", "startup_failed",
			)
			os.Exit(1) // Exit with error if server cannot start
		}

		// This log occurs when server.Shutdown() is called
		s.logger.Info("HTTP server listener stopped",
			"component", "http_server",
			"address", server.Addr,
			"result", "listener_stopped",
		)
	}()

	// Setup graceful shutdown signal handling
	shutdownSignal := make(chan os.Signal, 1)
	signal.Notify(shutdownSignal, os.Interrupt, syscall.SIGTERM)

	s.logger.Info("server is fully operational and ready to handle requests",
		"component", "http_server",
		"status", "running",
		"pid", os.Getpid(),
		"listen_address", server.Addr,
		"full_startup_duration_ms", time.Since(s.startTime).Milliseconds(),
		"signal_handling", "enabled",
		"graceful_shutdown", "enabled",
	)
	s.logger.Info("send SIGTERM, SIGINT, or press Ctrl+C to initiate graceful shutdown")

	// Wait for shutdown signal
	sig := <-shutdownSignal
	s.logger.Info("received shutdown signal",
		"component", "http_server",
		"signal", sig.String(),
		"timestamp", time.Now().Format(time.RFC3339),
		"server_uptime_seconds", time.Since(s.startTime).Seconds(),
	)

	// Begin graceful shutdown process
	shutdownStart := time.Now()
	s.logger.Info("initiating graceful shutdown sequence",
		"component", "http_server",
		"grace_period_seconds", 30,
		"timestamp", shutdownStart.Format(time.RFC3339),
	)

	// Create shutdown context with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Attempt graceful shutdown
	s.logger.Info("shutting down HTTP server gracefully",
		"component", "http_server",
		"grace_period_seconds", 30,
		"active_connections", "draining",
	)

	err := server.Shutdown(shutdownCtx)
	if err != nil {
		s.logger.Error("graceful shutdown failed, forcing termination",
			"component", "http_server",
			"error", err,
			"shutdown_attempt_duration_ms", time.Since(shutdownStart).Milliseconds(),
			"result", "forced_shutdown",
		)
		// Force close remaining connections
		if closeErr := server.Close(); closeErr != nil {
			s.logger.Error("failed to force-close server",
				"component", "http_server",
				"error", closeErr,
			)
		}
		os.Exit(1)
	}

	// Shutdown completed successfully
	shutdownDuration := time.Since(shutdownStart)
	totalUptime := time.Since(s.startTime)

	s.logger.Info("HTTP server shutdown completed successfully",
		"component", "http_server",
		"shutdown_duration_ms", shutdownDuration.Milliseconds(),
		"shutdown_duration_seconds", shutdownDuration.Seconds(),
		"total_uptime_seconds", totalUptime.Seconds(),
		"total_uptime_minutes", totalUptime.Minutes(),
		"start_time", s.startTime.Format(time.RFC3339),
		"end_time", time.Now().Format(time.RFC3339),
		"result", "graceful_shutdown_complete",
	)
}

// GetUptime returns the server's current uptime duration.
// Useful for health checks and monitoring.
func (s *Server) GetUptime() time.Duration {
	if s.startTime.IsZero() {
		return 0
	}
	return time.Since(s.startTime)
}

// Health returns a simple health status for monitoring systems.
// Can be extended to include component health checks (database, S3, etc.).
func (s *Server) Health() map[string]interface{} {
	return map[string]interface{}{
		"status":    "healthy",
		"uptime":    s.GetUptime().String(),
		"timestamp": time.Now().Format(time.RFC3339),
		"component": "http_server",
	}
}
