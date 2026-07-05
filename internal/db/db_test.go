package db

import (
	"testing"
)

func TestDBOpenAndInit(t *testing.T) {
	database, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open memory db: %v", err)
	}
	defer database.Close()

	// Verify we can insert and query from user_settings to check basic operations
	_, err = database.Conn.Exec("INSERT INTO user_settings (key, value) VALUES (?, ?)", "daily_budget_minutes", "20")
	if err != nil {
		t.Errorf("Failed to insert setting: %v", err)
	}

	var val string
	err = database.Conn.QueryRow("SELECT value FROM user_settings WHERE key = ?", "daily_budget_minutes").Scan(&val)
	if err != nil {
		t.Errorf("Failed to query setting: %v", err)
	}
	if val != "20" {
		t.Errorf("Expected 20, got %s", val)
	}
}

func TestSeedAndGetUnusedItems(t *testing.T) {
	database, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open memory db: %v", err)
	}
	defer database.Close()

	itemsToSeed := []Item{
		{
			Domain: "vocab",
			Content: ItemContent{
				Question:     "What is the meaning of 食べる?",
				Choices:      []string{"to eat", "to drink", "to sleep", "to run"},
				CorrectIndex: 0,
			},
			JLPTLevel:   "N5",
			DifficultyB: -2.0,
		},
		{
			Domain: "vocab",
			Content: ItemContent{
				Question:     "What is the meaning of 飲む?",
				Choices:      []string{"to eat", "to drink", "to sleep", "to run"},
				CorrectIndex: 1,
			},
			JLPTLevel:   "N5",
			DifficultyB: -1.8,
		},
	}

	err = database.SeedItems(itemsToSeed)
	if err != nil {
		t.Fatalf("Failed to seed items: %v", err)
	}

	// Create a placement session
	var sessionID int64
	err = database.Conn.QueryRow("INSERT INTO placement_sessions DEFAULT VALUES RETURNING id").Scan(&sessionID)
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	// Check unused items
	unused, err := database.GetUnusedItemsForSession(sessionID, "vocab")
	if err != nil {
		t.Fatalf("Failed to get unused items: %v", err)
	}
	if len(unused) != 2 {
		t.Errorf("Expected 2 unused items, got %d", len(unused))
	}

	// Insert a response for the first item
	_, err = database.Conn.Exec(`
		INSERT INTO placement_responses (session_id, domain, item_id, correct, theta_estimate_after)
		VALUES (?, ?, ?, ?, ?)
	`, sessionID, "vocab", unused[0].ID, true, -1.5)
	if err != nil {
		t.Fatalf("Failed to insert response: %v", err)
	}

	// Check unused items again
	unused2, err := database.GetUnusedItemsForSession(sessionID, "vocab")
	if err != nil {
		t.Fatalf("Failed to get unused items after response: %v", err)
	}
	if len(unused2) != 1 {
		t.Errorf("Expected 1 unused item, got %d", len(unused2))
	}
	if unused2[0].ID != unused[1].ID {
		t.Errorf("Expected remaining item to be ID %d, got %d", unused[1].ID, unused2[0].ID)
	}
}
