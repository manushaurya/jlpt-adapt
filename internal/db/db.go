package db

import (
	"database/sql"
	"encoding/json"
	"fmt"

	_ "modernc.org/sqlite"
)

type DB struct {
	Conn *sql.DB
}

type ItemContent struct {
	Question     string   `json:"question"`
	Choices      []string `json:"choices"`
	CorrectIndex int      `json:"correct_index"`
}

type Item struct {
	ID          int64       `json:"id"`
	Domain      string      `json:"domain"`
	Content     ItemContent `json:"content"`
	JLPTLevel   string      `json:"jlpt_level"`
	DifficultyB float64     `json:"difficulty_b"`
}

// Open opens the SQLite database and executes schema initialization.
func Open(dbPath string) (*DB, error) {
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Enable WAL mode and foreign key constraints
	if _, err := conn.Exec("PRAGMA journal_mode = WAL;"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to enable WAL: %w", err)
	}
	if _, err := conn.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to enable foreign keys: %w", err)
	}

	db := &DB{Conn: conn}
	if err := db.initSchema(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return db, nil
}

func (db *DB) Close() error {
	return db.Conn.Close()
}

func (db *DB) initSchema() error {
	schema := []string{
		`CREATE TABLE IF NOT EXISTS items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			domain TEXT NOT NULL,
			content TEXT NOT NULL,         -- JSON string
			jlpt_level TEXT NOT NULL,
			difficulty_b REAL NOT NULL
		);`,

		`CREATE TABLE IF NOT EXISTS placement_sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			started_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			completed_at DATETIME
		);`,

		`CREATE TABLE IF NOT EXISTS placement_responses (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id INTEGER REFERENCES placement_sessions(id) ON DELETE CASCADE,
			domain TEXT NOT NULL,
			item_id INTEGER REFERENCES items(id),
			correct BOOLEAN NOT NULL,
			theta_estimate_after REAL NOT NULL,
			ts DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,

		`CREATE TABLE IF NOT EXISTS domain_ability (
			session_id INTEGER REFERENCES placement_sessions(id) ON DELETE CASCADE,
			domain TEXT NOT NULL,
			theta REAL NOT NULL,
			credible_interval_low REAL NOT NULL,
			credible_interval_high REAL NOT NULL,
			items_administered INTEGER NOT NULL,
			last_updated DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (session_id, domain)
		);`,

		`CREATE TABLE IF NOT EXISTS review_state (
			user_item_id INTEGER PRIMARY KEY AUTOINCREMENT,
			item_id INTEGER REFERENCES items(id) ON DELETE CASCADE,
			domain TEXT NOT NULL,
			ease_factor REAL DEFAULT 2.5,
			interval_days INTEGER DEFAULT 0,
			repetitions INTEGER DEFAULT 0,
			due_date DATE NOT NULL,
			last_reviewed DATE,
			first_seen DATE DEFAULT CURRENT_DATE,
			mastered BOOLEAN DEFAULT FALSE
		);`,

		`CREATE TABLE IF NOT EXISTS daily_sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_date DATE NOT NULL UNIQUE,
			minutes_spent REAL,
			domains_touched TEXT,        -- JSON array
			items_reviewed INTEGER,
			budget_minutes INTEGER,
			completed_at DATETIME
		);`,

		`CREATE TABLE IF NOT EXISTS user_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
	}

	for _, query := range schema {
		if _, err := db.Conn.Exec(query); err != nil {
			return fmt.Errorf("failed executing migration: %w", err)
		}
	}
	return nil
}

// SeedItems seeds questions into the database. It handles JSON serialization.
func (db *DB) SeedItems(items []Item) error {
	tx, err := db.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO items (domain, content, jlpt_level, difficulty_b) 
		VALUES (?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, item := range items {
		contentJSON, err := json.Marshal(item.Content)
		if err != nil {
			return fmt.Errorf("failed to marshal content: %w", err)
		}
		_, err = stmt.Exec(item.Domain, string(contentJSON), item.JLPTLevel, item.DifficultyB)
		if err != nil {
			return fmt.Errorf("failed to insert item: %w", err)
		}
	}

	return tx.Commit()
}

// GetUnusedItemsForSession returns all items of a domain that have not yet been answered in a placement session.
func (db *DB) GetUnusedItemsForSession(sessionID int64, domain string) ([]Item, error) {
	rows, err := db.Conn.Query(`
		SELECT id, domain, content, jlpt_level, difficulty_b 
		FROM items 
		WHERE domain = ? 
		  AND id NOT IN (
		      SELECT item_id FROM placement_responses WHERE session_id = ? AND domain = ?
		  )
	`, domain, sessionID, domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []Item
	for rows.Next() {
		var item Item
		var contentStr string
		err := rows.Scan(&item.ID, &item.Domain, &contentStr, &item.JLPTLevel, &item.DifficultyB)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(contentStr), &item.Content); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// SeedMockDataIfEmpty checks if the database is empty of items, and if so seeds it.
func (db *DB) SeedMockDataIfEmpty() error {
	var count int
	err := db.Conn.QueryRow("SELECT count(*) FROM items").Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	var items []Item
	levels := []struct {
		name  string
		theta float64
	}{
		{"N5", -2.0},
		{"N4", -1.0},
		{"N3", 0.0},
		{"N2", 1.0},
	}

	// Generate 20 items per domain
	domains := []string{"vocab", "kanji", "grammar"}
	for _, domain := range domains {
		for i := 0; i < 20; i++ {
			// Alternate levels
			lvlStruct := levels[i%len(levels)]
			// Add slight jitter
			jitter := -0.2 + (float64(i%5) * 0.1) // ranges from -0.2 to +0.2
			diff := lvlStruct.theta + jitter

			var q string
			var choices []string
			var correctIdx int

			switch domain {
			case "vocab":
				q = fmt.Sprintf("What is the meaning of [Word-%s-%d]?", lvlStruct.name, i+1)
				choices = []string{"Meaning A (Correct)", "Meaning B", "Meaning C", "Meaning D"}
				correctIdx = 0
			case "kanji":
				q = fmt.Sprintf("What is the correct reading or kanji representation for [Kanji-%s-%d]?", lvlStruct.name, i+1)
				choices = []string{"Option 1", "Option 2 (Correct)", "Option 3", "Option 4"}
				correctIdx = 1
			case "grammar":
				q = fmt.Sprintf("Select the correct particle or grammar structure for [Grammar-%s-%d]?", lvlStruct.name, i+1)
				choices = []string{"Option 1", "Option 2", "Option 3 (Correct)", "Option 4"}
				correctIdx = 2
			}

			items = append(items, Item{
				Domain:      domain,
				JLPTLevel:   lvlStruct.name,
				DifficultyB: diff,
				Content: ItemContent{
					Question:     q,
					Choices:      choices,
					CorrectIndex: correctIdx,
				},
			})
		}
	}

	return db.SeedItems(items)
}

