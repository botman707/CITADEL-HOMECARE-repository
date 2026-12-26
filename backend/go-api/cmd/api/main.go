package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"citadel-homecare/go-api/internal/httpapi"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	environment := os.Getenv("APP_ENV")
	var encryptionKey []byte
	if rawKey := os.Getenv("AUTH_ENCRYPTION_KEY"); rawKey != "" {
		var err error
		encryptionKey, err = httpapi.ParseTOTPEncryptionKey(rawKey)
		if err != nil {
			log.Fatal("AUTH_ENCRYPTION_KEY must be base64-encoded 32 random bytes")
		}
	} else if environment == "production" {
		log.Fatal("AUTH_ENCRYPTION_KEY must be configured in production")
	}
	intakeProxyToken := os.Getenv("INTAKE_PROXY_TOKEN")
	if environment == "production" &&
		(len(intakeProxyToken) < 32 || strings.HasPrefix(intakeProxyToken, "replace-with-")) {
		log.Fatal("INTAKE_PROXY_TOKEN must be configured with at least 32 characters in production")
	}

	address := os.Getenv("GO_API_ADDR")
	if address == "" {
		address = ":8080"
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL must be configured")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	databaseContext, databaseCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := db.PingContext(databaseContext); err != nil {
		databaseCancel()
		log.Fatalf("connect to database: %v", err)
	}
	databaseCancel()
	migrationContext, migrationCancel := context.WithTimeout(context.Background(), 15*time.Second)
	if err := httpapi.MigrateSchema(migrationContext, db); err != nil {
		migrationCancel()
		log.Fatalf("run database schema migrations: %v", err)
	}
	migrationCancel()

	if len(os.Args) > 2 && os.Args[1] == "admin" && os.Args[2] == "create-user" {
		flags := flag.NewFlagSet("admin create-user", flag.ExitOnError)
		email := flags.String("email", "", "initial user's email address")
		role := flags.String("role", "", "initial user's role: admin or staff")
		flags.Usage = func() {
			fmt.Fprintln(flags.Output(), "Usage: go-api admin create-user --email address --role admin|staff")
			flags.PrintDefaults()
		}
		if err := flags.Parse(os.Args[3:]); err != nil {
			log.Fatalf("parse create-user command: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		user, password, err := httpapi.BootstrapUser(ctx, db, *email, *role)
		cancel()
		if err != nil {
			log.Fatalf("create initial user: %v", err)
		}
		fmt.Printf("Created initial %s account %s (id %d).\nOne-time password: %s\n", user.Role, user.Email, user.ID, password)
		return
	}

	server := &http.Server{
		Addr: address,
		Handler: httpapi.NewWithConfig(httpapi.Config{
			DB:                     db,
			Environment:            environment,
			AdminToken:             os.Getenv("ADMIN_DEV_TOKEN"),
			IntakeProxyToken:       intakeProxyToken,
			TOTPEncryptionKey:      encryptionKey,
			AnalyticsURL:           os.Getenv("PYTHON_SERVICE_URL"),
			InternalAnalyticsToken: os.Getenv("INTERNAL_ANALYTICS_TOKEN"),
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("Go API listening on %s", address)
		serverErrors <- server.ListenAndServe()
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("start Go API: %v", err)
		}
	case sig := <-signals:
		log.Printf("received %s; shutting down", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
			if closeErr := server.Close(); closeErr != nil {
				log.Printf("close server: %v", closeErr)
			}
		}
		if err := <-serverErrors; !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("stop Go API: %v", err)
		}
	}
}
