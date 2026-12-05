package main

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"roostmail/backend/internal/auth"
	"roostmail/backend/internal/platform/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Recovery link could not be created. Check the account and database configuration.")
		os.Exit(1)
	}
}
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, "Account email: ")
	reader := bufio.NewReader(os.Stdin)
	email, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	token, expires, err := auth.CreateRecovery(ctx, db, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Share privately with the verified account owner. Expires at %s.\n%s/reset-password#token=%s\n", expires.UTC().Format(time.RFC3339), cfg.AppOrigin, url.QueryEscape(token))
	return nil
}
