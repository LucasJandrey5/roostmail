package main

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"roostmail/backend/db"
	"roostmail/backend/internal/platform/config"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Migration failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	connectionURL, err := config.DatabaseURL()
	if err != nil {
		return err
	}
	connection, err := sql.Open("pgx", connectionURL)
	if err != nil {
		return err
	}
	defer connection.Close()
	command := "up"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	goose.SetBaseFS(db.Migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.RunContext(ctx, command, connection, "migrations")
}
