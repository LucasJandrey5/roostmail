package main

import (
	"bufio"
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"roostmail/backend/internal/auth"
	"roostmail/backend/internal/platform/config"
	"strings"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Authenticator reset failed. Check the account and database configuration.")
		os.Exit(1)
	}
}
func run() error {
	address, err := config.DatabaseURL()
	if err != nil {
		return err
	}
	reader := bufio.NewReader(os.Stdin)
	fmt.Fprint(os.Stderr, "Verified account email: ")
	email, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, "This removes the authenticator and recovery codes and revokes all sessions. Type RESET to continue: ")
	confirm, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(confirm) != "RESET" {
		return fmt.Errorf("reset cancelled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer db.Close()
	if err = auth.ResetTOTP(ctx, db, strings.ToLower(strings.TrimSpace(email))); err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "Authenticator reset. Required policy still applies on the next sign-in.")
	return nil
}
