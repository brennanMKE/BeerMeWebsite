// Package testdb gives a test its own migrated PostgreSQL database.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/db"
)

// URL is the server the test databases are created on:
// TEST_DATABASE_URL, default the local socket.
func URL() string {
	if u := os.Getenv("TEST_DATABASE_URL"); u != "" {
		return u
	}
	return "postgres:///postgres?host=/tmp"
}

// New creates a fresh database, migrates it, and drops it after the test.
func New(t *testing.T) *pgxpool.Pool {
	pool, _ := NewWithURL(t)
	return pool
}

// NewWithURL is New, also returning the database's connection string.
// It skips the test when no server is reachable, unless CI is set.
func NewWithURL(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, URL())
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("testdb: %v", err)
		}
		t.Skipf("testdb: no PostgreSQL (%v); set TEST_DATABASE_URL", err)
	}
	b := make([]byte, 6)
	rand.Read(b)
	name := "beerme_test_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	pcfg, err := pgxpool.ParseConfig(URL())
	if err != nil {
		t.Fatal(err)
	}
	pcfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		admin.Close(context.Background())
	})
	if err := db.Migrate(ctx, pool, nil); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(URL())
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return pool, u.String()
}
