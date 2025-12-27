package main

import (
	"context"
	"io"
	"log"
	"log/slog"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/joho/godotenv"
)

// main is the entry point for the student management application.
// It initializes all components including configuration, AWS S3 client,
// database connection, HTTP handler, and starts the web server.
func main() {
	// Track overall application startup time
	appStartTime := time.Now()

	// Open log file for writing
	logFile, err := os.OpenFile("app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		log.Fatal("failed to open log file:", err)
	}
	defer logFile.Close()

	// Create a multi-writer to log to both file and stdout
	writer := io.MultiWriter(logFile, os.Stdout)

	// Initialize structured JSON logger for production-ready logging
	logger := slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// Set as default logger for components that use slog.Default()
	slog.SetDefault(logger)

	logger.Info("application starting up",
		"timestamp", appStartTime.Format(time.RFC3339),
		"pid", os.Getpid(),
	)

	// Phase 1: Environment Configuration
	logger.Info("phase 1: loading environment configuration")
	envLoadStartTime := time.Now()

	err = godotenv.Load()
	if err != nil {
		// Log as warning if .env file is missing but continue with system environment variables
		logger.Warn("could not load .env file, falling back to system environment variables",
			"error", err,
			"duration_ms", time.Since(envLoadStartTime).Milliseconds(),
		)
	} else {
		logger.Info("environment variables loaded from .env file",
			"duration_ms", time.Since(envLoadStartTime).Milliseconds(),
			"env_file_found", true,
		)
	}

	// Phase 2: AWS S3 Configuration
	logger.Info("phase 2: configuring AWS S3 client")
	s3ConfigStartTime := time.Now()

	// Load AWS SDK configuration with default credential chain
	// This will check environment variables, shared config files, and EC2 instance metadata
	awsConfig, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		logger.Error("failed to load AWS configuration, S3 functionality will be disabled",
			"error", err,
			"duration_ms", time.Since(s3ConfigStartTime).Milliseconds(),
		)
		// Continue without S3 - application can still function with database-only operations
	} else {
		logger.Info("AWS configuration loaded successfully",
			"duration_ms", time.Since(s3ConfigStartTime).Milliseconds(),
			"region", awsConfig.Region,
		)
	}

	// Initialize S3 client (will be nil if AWS config failed)
	var s3Client *S3
	if awsConfig.Region != "" {
		s3Bucket := os.Getenv("S3_BUCKET")
		if s3Bucket == "" {
			logger.Warn("S3_BUCKET environment variable not set, S3 functionality will be disabled")
		} else {
			s3Client = NewS3(awsConfig, s3Bucket)
			logger.Info("S3 client initialized",
				"bucket", s3Bucket,
				"s3_available", s3Client != nil,
			)
		}
	}

	// Phase 3: Database Connection
	logger.Info("phase 3: establishing database connection")
	dbConnectStartTime := time.Now()

	// Retrieve database connection parameters from environment
	dbHost := os.Getenv("DB_HOST")
	dbPort := os.Getenv("DB_PORT")
	dbName := os.Getenv("DB_DATABASE")
	dbUser := os.Getenv("DB_USERNAME")
	// Note: Not logging password for security reasons

	var storage Storage
	var dbError error

	if dbHost == "" || dbName == "" || dbUser == "" {
		logger.Warn("database environment variables not fully configured, using null storage")
		storage = NewNullStorage(logger)
		dbError = nil
	} else {
		storage, dbError = NewMySQL(dbHost, dbPort, dbName, dbUser, os.Getenv("DB_PASSWORD"), logger)

		if dbError != nil {
			logger.Error("database connection failed, falling back to null storage",
				"error", dbError,
				"duration_ms", time.Since(dbConnectStartTime).Milliseconds(),
				"host", dbHost,
				"port", dbPort,
				"database", dbName,
				"user", dbUser,
			)
			storage = NewNullStorage(logger)
		} else {
			// Setup deferred database connection cleanup
			defer func() {
				closeStartTime := time.Now()
				err := storage.Close()
				if err != nil {
					logger.Error("error closing database connection",
						"error", err,
						"duration_ms", time.Since(closeStartTime).Milliseconds(),
					)
				} else {
					logger.Info("database connection closed cleanly",
						"duration_ms", time.Since(closeStartTime).Milliseconds(),
					)
				}
			}()

			logger.Info("database connection established successfully",
				"duration_ms", time.Since(dbConnectStartTime).Milliseconds(),
				"host", dbHost,
				"port", dbPort,
				"database", dbName,
				"user", dbUser,
				"storage_type", "MySQL",
			)
		}
	}

	// Phase 4: HTTP Handler Initialization
	logger.Info("phase 4: initializing HTTP handler")
	handlerInitStartTime := time.Now()

	// Create HTTP handler with all dependencies
	var handler *Handler
	if s3Client != nil {
		handler = NewHandler(storage, logger, s3Client)
	} else {
		// Pass nil S3 client if not available
		handler = NewHandler(storage, logger, nil)
	}

	// Propagate database error to handler for displaying user-facing warnings
	if dbError != nil {
		handler.DatabaseError = dbError
		logger.Warn("database error propagated to handler for user notification")
	}

	logger.Info("HTTP handler initialized",
		"duration_ms", time.Since(handlerInitStartTime).Milliseconds(),
		"has_storage", storage != nil,
		"has_s3", s3Client != nil,
		"has_db_error", dbError != nil,
	)

	// Phase 5: HTTP Server Initialization
	logger.Info("phase 5: initializing HTTP server")
	serverInitStartTime := time.Now()

	server := NewServer(handler, logger)

	logger.Info("HTTP server initialized",
		"duration_ms", time.Since(serverInitStartTime).Milliseconds(),
		"server_type", "HTTP",
	)

	// Application startup summary
	totalInitTime := time.Since(appStartTime)
	logger.Info("application initialization complete",
		"total_duration_ms", totalInitTime.Milliseconds(),
		"total_duration_seconds", totalInitTime.Seconds(),
		"components_initialized", 4, // env, s3, db, handler, server
		"operational_mode", func() string {
			if dbError == nil && s3Client != nil {
				return "full"
			} else if dbError == nil {
				return "database-only"
			} else if s3Client != nil {
				return "s3-only"
			}
			return "null-storage"
		}(),
		"readiness_status", "ready",
	)

	// Phase 6: Start HTTP Server
	logger.Info("phase 6: starting HTTP server listener",
		"timestamp", time.Now().Format(time.RFC3339),
		"listen_address", ":8080", // Assuming default port, adjust if configurable
	)

	// This will block until server is stopped
	serverStartTime := time.Now()
	server.Start()

	// Log when server stops (though server.Start() typically blocks forever)
	logger.Info("HTTP server stopped",
		"uptime_seconds", time.Since(serverStartTime).Seconds(),
		"timestamp", time.Now().Format(time.RFC3339),
	)
}
