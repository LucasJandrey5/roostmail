package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"roostmail/backend/internal/platform/config"
	"roostmail/backend/internal/providers"
	"time"
)

func main() {
	oldPath := flag.String("old-key-file", "", "Existing raw 32-byte provider master key file")
	newPath := flag.String("new-key-file", "", "New raw 32-byte provider master key file")
	flag.Parse()
	oldKey, err := os.ReadFile(*oldPath)
	if err != nil {
		fail()
	}
	newKey, err := os.ReadFile(*newPath)
	if err != nil {
		fail()
	}
	url, err := config.DatabaseURL()
	if err != nil {
		fail()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		fail()
	}
	defer db.Close()
	count, err := providers.RotateMasterKey(ctx, db, oldKey, newKey)
	if err != nil {
		fail()
	}
	fmt.Printf("Re-encrypted %d credentials and callback secrets. Configure the new master key before restarting API and worker.\n", count)
}
func fail() {
	fmt.Fprintln(os.Stderr, "Provider key rotation failed. Verify key files and database access; no secret details are logged.")
	os.Exit(1)
}
