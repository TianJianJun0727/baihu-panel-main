package database

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
)

// Called once on SQLite connection setup, never toggled inside a request transaction.
func configureWebhookSQLite(db *sql.DB) error {
	mode := strings.ToUpper(os.Getenv("BH_SQLITE_SYNCHRONOUS"))
	enabled := os.Getenv("BH_WEBHOOK_ENABLED") == "true"
	if mode == "" {
		mode = "NORMAL"
		if enabled {
			mode = "FULL"
		}
	}
	if mode != "NORMAL" && mode != "FULL" {
		return fmt.Errorf("BH_SQLITE_SYNCHRONOUS must be NORMAL or FULL")
	}
	if enabled && mode != "FULL" {
		return fmt.Errorf("Webhook requires BH_SQLITE_SYNCHRONOUS=FULL")
	}
	var journal string
	if e := db.QueryRow("PRAGMA journal_mode=WAL").Scan(&journal); e != nil {
		return e
	}
	if enabled && journal != "wal" {
		return fmt.Errorf("Webhook requires a file-backed WAL SQLite database")
	}
	if _, e := db.Exec("PRAGMA synchronous=" + mode); e != nil {
		return e
	}
	var actual int
	if e := db.QueryRow("PRAGMA synchronous").Scan(&actual); e != nil {
		return e
	}
	if enabled && actual != 2 {
		return fmt.Errorf("SQLite FULL synchronous mode did not take effect")
	}
	return nil
}
