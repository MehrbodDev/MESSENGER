package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/MehrbodDev/MESSENGER/backend/internal/config"
	"github.com/MehrbodDev/MESSENGER/backend/internal/httpapi"
	"github.com/MehrbodDev/MESSENGER/backend/internal/identity"
	"github.com/MehrbodDev/MESSENGER/backend/internal/infrastructure/nats"
	postgresinfra "github.com/MehrbodDev/MESSENGER/backend/internal/infrastructure/postgres"
	redisinfra "github.com/MehrbodDev/MESSENGER/backend/internal/infrastructure/redis"
	"github.com/MehrbodDev/MESSENGER/backend/internal/messaging"
	postgresrepo "github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/session"
)

type healthResponse struct {
	Status string `json:"status"`
}

type readinessResponse struct {
	Status   string            `json:"status"`
	Services map[string]string `json:"services"`
}

func main() {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	startupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	db, err := postgresinfra.Connect(startupCtx, cfg.PostgresURL)
	if err != nil {
		log.Fatalf("PostgreSQL connection failed: %v", err)
	}
	defer db.Close()

	cache, err := redisinfra.Connect(
		startupCtx,
		cfg.RedisAddr,
		cfg.RedisPassword,
		cfg.RedisDB,
	)
	if err != nil {
		log.Fatalf("Redis connection failed: %v", err)
	}
	defer cache.Close()

	messageBus, err := nats.Connect(cfg.NATSURL)
	if err != nil {
		log.Fatalf("NATS connection failed: %v", err)
	}
	defer messageBus.Close()

	// Initialize repositories.
	userRepository := postgresrepo.NewUserRepository(db)
	sessionRepository := postgresrepo.NewSessionRepository(db)
	conversationRepository := postgresrepo.NewConversationRepository(db)
	messageRepository := postgresrepo.NewMessageRepository(db)

	// Initialize application services.
	identityService := identity.NewService(userRepository)
	sessionService := session.NewService(sessionRepository)
	messagingService := messaging.NewService(
		conversationRepository,
		messageRepository,
	)

	// Initialize HTTP handlers.
	authHandler := httpapi.NewAuthHandler(
		identityService,
		sessionService,
	)
	authMiddleware := httpapi.NewAuthMiddleware(sessionService)
	messagingHandler := httpapi.NewMessagingHandler(messagingService)

	mux := http.NewServeMux()

	// Authentication routes.
	authHandler.RegisterRoutes(mux)

	// Authenticated messaging routes.
	messagingHandler.RegisterRoutes(mux, authMiddleware.Require)

	// Health endpoint.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, healthResponse{
			Status: "ok",
		})
	})

	// Readiness endpoint.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		checkCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		services := map[string]string{}

		if err := db.Ping(checkCtx); err != nil {
			services["postgres"] = "unavailable"
		} else {
			services["postgres"] = "ok"
		}

		if err := cache.Ping(checkCtx).Err(); err != nil {
			services["redis"] = "unavailable"
		} else {
			services["redis"] = "ok"
		}

		if messageBus.Conn.IsConnected() {
			services["nats"] = "ok"
		} else {
			services["nats"] = "unavailable"
		}

		status := http.StatusOK
		result := "ready"

		for _, serviceStatus := range services {
			if serviceStatus != "ok" {
				status = http.StatusServiceUnavailable
				result = "not_ready"
				break
			}
		}

		writeJSON(w, status, readinessResponse{
			Status:   result,
			Services: services,
		})
	})

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)

	go func() {
		log.Printf("MESSENGER API listening on %s", cfg.HTTPAddr)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		log.Println("Shutdown signal received")

	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(),
		cfg.ShutdownTimeout,
	)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP shutdown error: %v", err)
		_ = server.Close()
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
