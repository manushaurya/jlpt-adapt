package db

import (
	"database/sql"
	"testing"
)

func TestSRSSeedingAndStats(t *testing.T) {
	database, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open memory db: %v", err)
	}
	defer database.Close()

	// Seed items
	items := []Item{
		{Domain: "vocab", JLPTLevel: "N5", DifficultyB: -2.0, Content: ItemContent{Question: "Q1"}},
		{Domain: "vocab", JLPTLevel: "N4", DifficultyB: -1.0, Content: ItemContent{Question: "Q2"}},
		{Domain: "vocab", JLPTLevel: "N3", DifficultyB: 0.0, Content: ItemContent{Question: "Q3"}},
		{Domain: "kanji", JLPTLevel: "N5", DifficultyB: -2.0, Content: ItemContent{Question: "Q4"}},
		{Domain: "grammar", JLPTLevel: "N5", DifficultyB: -2.0, Content: ItemContent{Question: "Q5"}},
	}
	if err := database.SeedItems(items); err != nil {
		t.Fatalf("Failed to seed items: %v", err)
	}

	// Mock domain ability for a placement session
	sessionID := int64(1)
	_, err = database.Conn.Exec(`
		INSERT INTO placement_sessions (id) VALUES (?)
	`, sessionID)
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	_, err = database.Conn.Exec(`
		INSERT INTO domain_ability (session_id, domain, theta, credible_interval_low, credible_interval_high, items_administered)
		VALUES (?, ?, ?, ?, ?, ?)
	`, sessionID, "vocab", -2.0, -3.0, -1.0, 10)
	if err != nil {
		t.Fatalf("Failed to insert domain ability: %v", err)
	}

	_, err = database.Conn.Exec(`
		INSERT INTO domain_ability (session_id, domain, theta, credible_interval_low, credible_interval_high, items_administered)
		VALUES (?, ?, ?, ?, ?, ?)
	`, sessionID, "kanji", -2.0, -3.0, -1.0, 10)
	if err != nil {
		t.Fatalf("Failed to insert domain ability: %v", err)
	}

	// Seed SRS queue from session
	if err := database.SeedSRSQueue(sessionID); err != nil {
		t.Fatalf("Failed to seed SRS queue: %v", err)
	}

	// Verify stats for vocab: 1 item should be close (theta = -2.0 matches DifficultyB = -2.0 and -1.0 within 1.2)
	total, mastered, learning, due, err := database.GetSRSStats("vocab")
	if err != nil {
		t.Fatalf("Failed to get stats: %v", err)
	}
	if total == 0 {
		t.Errorf("Expected positive item count, got %d", total)
	}
	if mastered != 0 {
		t.Errorf("Expected 0 mastered initially, got %d", mastered)
	}
	if learning != total {
		t.Errorf("Expected learning count to equal total, got learning=%d, total=%d", learning, total)
	}
	if due != total {
		t.Errorf("Expected due count to equal total, got due=%d, total=%d", due, total)
	}
}

func TestDailySessionAndStreak(t *testing.T) {
	database, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open memory db: %v", err)
	}
	defer database.Close()

	// Initially, streak should be 0
	streak, err := database.GetStreakInfo()
	if err != nil {
		t.Fatalf("Failed to get streak: %v", err)
	}
	if streak != 0 {
		t.Errorf("Expected streak 0, got %d", streak)
	}

	// Start daily session for today
	sessID, err := database.StartOrGetDailySession(20)
	if err != nil {
		t.Fatalf("Failed to start session: %v", err)
	}
	if sessID == 0 {
		t.Error("Expected valid session ID")
	}

	// Log activity
	err = database.LogSessionActivity(5.5, "vocab", 10)
	if err != nil {
		t.Fatalf("Failed to log activity: %v", err)
	}

	// Debug print rows
	rows, err := database.Conn.Query("SELECT id, session_date, completed_at FROM daily_sessions")
	if err != nil {
		t.Fatalf("Debug query failed: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var d string
		var completed sql.NullString
		rows.Scan(&id, &d, &completed)
		t.Logf("daily_session row: id=%d, date=%s, completed=%v", id, d, completed)
	}

	// Verify streak is now 1
	streak, err = database.GetStreakInfo()
	if err != nil {
		t.Fatalf("Failed to get streak: %v", err)
	}
	if streak != 1 {
		t.Errorf("Expected streak 1, got %d", streak)
	}
}
