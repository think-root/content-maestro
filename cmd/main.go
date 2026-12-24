package main

import (
	"content-maestro/internal/api"
	"content-maestro/internal/logger"
	"content-maestro/internal/middleware"
	"content-maestro/internal/models"
	"content-maestro/internal/schedule"
	"content-maestro/internal/server"
	"content-maestro/internal/store"
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/go-co-op/gocron"
	"github.com/joho/godotenv"
)

var log = logger.NewLogger()

type StoreInterface interface {
	Close() error
	InitializeDefaultSettings() error
	GetAllCronSettings() ([]models.CronSetting, error)
}

func main() {
	log.Debug("Starting content-maestro application")

	if err := godotenv.Load(); err != nil {
		log.Errorf("Error loading .env file: %v", err)
		log.Debug("Continuing without .env file - will use environment variables")
	} else {
		log.Debug(".env file loaded successfully")
	}

	var storeInstance store.StoreInterface
	var err error

	sqlitePath := os.Getenv("SQLITE_DB_PATH")
	if sqlitePath == "" {
		sqlitePath = filepath.Join(".", "data", "content-maestro.db")
		log.Debugf("SQLITE_DB_PATH not set, using default: %s", sqlitePath)
	}

	if err := os.MkdirAll(filepath.Dir(sqlitePath), 0755); err != nil {
		log.Errorf("Error creating database directory: %v", err)
		return
	}

	log.Debugf("Attempting to connect to SQLite database at %s...", sqlitePath)
	sqliteStore, err := store.NewSQLiteStore(sqlitePath)
	if err != nil {
		log.Errorf("Error initializing SQLite store: %v", err)
		return
	}
	storeInstance = sqliteStore
	defer storeInstance.Close()
	log.Debug("SQLite store initialized successfully")

	if err := api.LoadAPIConfigs(storeInstance); err != nil {
		log.Errorf("Error loading API configurations: %v", err)
		return
	}
	log.Debug("API configurations loaded successfully")

	pgConfig := store.GetPostgresConfigFromEnv()
	shouldMigrate, err := store.ShouldMigrate(sqliteStore, pgConfig)
	if err != nil {
		log.Errorf("Error checking migration status: %v", err)
		return
	}

	if shouldMigrate {
		log.Debug("Starting migration from PostgreSQL to SQLite...")
		if err := store.MigrateFromPostgres(sqliteStore, pgConfig); err != nil {
			log.Errorf("Error during PostgreSQL to SQLite migration: %v", err)
			log.Debug("Continuing without migration - using fresh SQLite database")
		} else {
			log.Debug("Migration from PostgreSQL completed successfully")
		}
	}

	log.Debug("Creating tmp/gh_project_img directory")
	if err := os.MkdirAll("tmp/gh_project_img", 0777); err != nil {
		log.Errorf("Error creating tmp/gh_project_img directory: %v", err)
		return
	}
	log.Debug("Directory tmp/gh_project_img created successfully")

	if err := storeInstance.InitializeDefaultSettings(); err != nil {
		log.Errorf("Error initializing default settings: %v", err)
		return
	}
	schedulers := map[string]*gocron.Scheduler{
		"collect": schedule.CollectCron(storeInstance),
		"message": schedule.MessageCron(storeInstance),
	}

	jobs := schedule.InitJobs(storeInstance)

	cronAPI := server.NewCronAPI(storeInstance, schedulers, jobs)

	mux := http.NewServeMux()

	// Docker checks this one, so it needs no token and is not logged
	mux.HandleFunc("/healthz", server.HealthHandler(storeInstance))

	mux.Handle("/api/crons", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.GetCrons)))))
	mux.Handle("/api/crons/collect/schedule", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.UpdateSchedule)))))
	mux.Handle("/api/crons/message/schedule", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.UpdateSchedule)))))
	mux.Handle("/api/crons/collect/status", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.UpdateStatus)))))
	mux.Handle("/api/crons/message/status", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.UpdateStatus)))))
	mux.Handle("/api/collect-settings", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.HandleCollectSettings)))))
	mux.Handle("/api/prompt-settings", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.HandlePromptSettings)))))
	mux.Handle("/api/cron-history", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.GetCronHistory)))))
	mux.Handle("/api/message/retry", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.RetryMessagePost)))))
	mux.Handle("/api/message/publish", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.PublishMessageNow)))))
	mux.Handle("/api/api-configs", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.HandleAPIConfigs)))))
	mux.Handle("/api/api-configs/", middleware.LoggingMiddleware(middleware.CorsMiddleware(middleware.AuthMiddleware(http.HandlerFunc(cronAPI.HandleAPIConfig)))))

	fs := http.FileServer(http.Dir("./tmp/gh_project_img"))
	mux.Handle("/images/", http.StripPrefix("/images/", fs))

	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8080"
	}

	// Docker sends SIGTERM to stop the container
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Errorf("Error starting server: %v", err)
		return
	}
	log.Debugf("Server starting on port %s", port)
	stopJobs := func() {
		log.Debug("Shutting down, waiting for the running jobs and requests")
		server.StopSchedulers(schedulers)
	}
	if err := server.Serve(ctx, ln, mux, stopJobs, server.ShutdownTimeout); err != nil {
		log.Errorf("Server stopped with an error: %v", err)
		return
	}
	log.Debug("Server stopped")
}
