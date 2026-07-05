package mcp

import (
	"jlpt-sensai/internal/db"
	"testing"
)

func TestNewServer(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open database: %v", err)
	}
	defer database.Close()

	srv := NewServer(database)
	if srv == nil {
		t.Fatal("Expected server instance, got nil")
	}
	if srv.DB != database {
		t.Error("Database ref mismatch")
	}
}
