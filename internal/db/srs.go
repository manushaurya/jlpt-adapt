package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type ReviewItem struct {
	UserItemID   int64       `json:"user_item_id"`
	ItemID       int64       `json:"item_id"`
	Domain       string      `json:"domain"`
	EaseFactor   float64     `json:"ease_factor"`
	IntervalDays int         `json:"interval_days"`
	Repetitions  int         `json:"repetitions"`
	DueDate      string      `json:"due_date"`
	LastReviewed *string     `json:"last_reviewed,omitempty"`
	FirstSeen    string      `json:"first_seen"`
	Mastered     bool        `json:"mastered"`
	Content      ItemContent `json:"content"`
	DifficultyB  float64     `json:"difficulty_b"`
	JLPTLevel    string      `json:"jlpt_level"`
}

// SeedSRSQueue populates the review_state table using placement test theta estimates.
func (db *DB) SeedSRSQueue(sessionID int64) error {
	// 1. Fetch domain abilities
	rows, err := db.Conn.Query(`
		SELECT domain, theta FROM domain_ability WHERE session_id = ?
	`, sessionID)
	if err != nil {
		return fmt.Errorf("failed to fetch abilities: %w", err)
	}
	defer rows.Close()

	abilities := make(map[string]float64)
	for rows.Next() {
		var domain string
		var theta float64
		if err := rows.Scan(&domain, &theta); err != nil {
			return err
		}
		abilities[domain] = theta
	}

	tx, err := db.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Seed items for each domain near the estimated theta
	for domain, theta := range abilities {
		// Select items within 1.0 logit of theta. If we get too few items, fall back to a larger range.
		itemRows, err := tx.Query(`
			SELECT id FROM items 
			WHERE domain = ? 
			  AND abs(difficulty_b - ?) <= 1.2
			ORDER BY abs(difficulty_b - ?) ASC
			LIMIT 30
		`, domain, theta, theta)
		if err != nil {
			return fmt.Errorf("failed to fetch candidate items: %w", err)
		}

		var itemIDs []int64
		for itemRows.Next() {
			var id int64
			if err := itemRows.Scan(&id); err != nil {
				itemRows.Close()
				return err
			}
			itemIDs = append(itemIDs, id)
		}
		itemRows.Close()

		// If too few items are close, grab any item from the closest levels
		if len(itemIDs) < 10 {
			fallbackRows, err := tx.Query(`
				SELECT id FROM items 
				WHERE domain = ?
				ORDER BY abs(difficulty_b - ?) ASC
				LIMIT 30
			`, domain, theta)
			if err != nil {
				return fmt.Errorf("failed to fetch fallback items: %w", err)
			}
			for fallbackRows.Next() {
				var id int64
				if err := fallbackRows.Scan(&id); err != nil {
					fallbackRows.Close()
					return err
				}
				itemIDs = append(itemIDs, id)
			}
			fallbackRows.Close()
		}

		// Insert into review_state
		stmt, err := tx.Prepare(`
			INSERT OR IGNORE INTO review_state (item_id, domain, due_date)
			VALUES (?, ?, CURRENT_DATE)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, id := range itemIDs {
			_, err = stmt.Exec(id, domain)
			if err != nil {
				return fmt.Errorf("failed to queue item %d: %w", id, err)
			}
		}
	}

	return tx.Commit()
}

// GetDueItems returns items due for review in the specified domain.
func (db *DB) GetDueItems(domain string) ([]ReviewItem, error) {
	rows, err := db.Conn.Query(`
		SELECT r.user_item_id, r.item_id, r.domain, r.ease_factor, r.interval_days, 
		       r.repetitions, r.due_date, r.last_reviewed, r.first_seen, r.mastered,
		       i.content, i.difficulty_b, i.jlpt_level
		FROM review_state r
		JOIN items i ON r.item_id = i.id
		WHERE r.domain = ? AND r.due_date <= CURRENT_DATE
		ORDER BY r.due_date ASC
	`, domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return db.scanReviewItems(rows)
}

// GetSRSStats returns high-level review statistics for a domain.
func (db *DB) GetSRSStats(domain string) (total, mastered, learning, due int, err error) {
	err = db.Conn.QueryRow(`
		SELECT 
			count(*),
			sum(case when mastered = 1 then 1 else 0 end),
			sum(case when mastered = 0 then 1 else 0 end),
			sum(case when due_date <= CURRENT_DATE then 1 else 0 end)
		FROM review_state
		WHERE domain = ?
	`, domain).Scan(&total, &mastered, &learning, &due)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, 0, 0, 0, nil
		}
		return 0, 0, 0, 0, err
	}
	return total, mastered, learning, due, nil
}

// GetReviewItemsByStatus returns list of reviews filtered by level and status.
func (db *DB) GetReviewItemsByStatus(domain string, level string, status string, limit int, offset int) ([]ReviewItem, error) {

	masteredVal := 0
	if status == "mastered" {
		masteredVal = 1
	}

	var sqlRows *sql.Rows
	var err error

	if level == "" {
		sqlRows, err = db.Conn.Query(`
			SELECT r.user_item_id, r.item_id, r.domain, r.ease_factor, r.interval_days, 
			       r.repetitions, r.due_date, r.last_reviewed, r.first_seen, r.mastered,
			       i.content, i.difficulty_b, i.jlpt_level
			FROM review_state r
			JOIN items i ON r.item_id = i.id
			WHERE r.domain = ? AND r.mastered = ?
			LIMIT ? OFFSET ?
		`, domain, masteredVal, limit, offset)
	} else {
		sqlRows, err = db.Conn.Query(`
			SELECT r.user_item_id, r.item_id, r.domain, r.ease_factor, r.interval_days, 
			       r.repetitions, r.due_date, r.last_reviewed, r.first_seen, r.mastered,
			       i.content, i.difficulty_b, i.jlpt_level
			FROM review_state r
			JOIN items i ON r.item_id = i.id
			WHERE r.domain = ? AND i.jlpt_level = ? AND r.mastered = ?
			LIMIT ? OFFSET ?
		`, domain, level, masteredVal, limit, offset)
	}

	if err != nil {
		return nil, err
	}
	defer sqlRows.Close()

	return db.scanReviewItems(sqlRows)
}

func (db *DB) scanReviewItems(rows *sql.Rows) ([]ReviewItem, error) {
	var items []ReviewItem
	for rows.Next() {
		var item ReviewItem
		var contentStr string
		var lastRev sql.NullString
		err := rows.Scan(
			&item.UserItemID, &item.ItemID, &item.Domain, &item.EaseFactor, &item.IntervalDays,
			&item.Repetitions, &item.DueDate, &lastRev, &item.FirstSeen, &item.Mastered,
			&contentStr, &item.DifficultyB, &item.JLPTLevel,
		)
		if err != nil {
			return nil, err
		}
		if lastRev.Valid {
			item.LastReviewed = &lastRev.String
		}
		if err := json.Unmarshal([]byte(contentStr), &item.Content); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// GetStreakInfo returns the current streak in days based on continuous daily session submissions.
func (db *DB) GetStreakInfo() (int, error) {
	rows, err := db.Conn.Query(`
		SELECT session_date FROM daily_sessions 
		WHERE completed_at IS NOT NULL
		ORDER BY session_date DESC
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	streak := 0
	todayStr := time.Now().Format("2006-01-02")
	yesterdayStr := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	var lastDateStr string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return 0, err
		}
		if len(d) > 10 {
			d = d[:10]
		}
		if streak == 0 {
			if d == todayStr || d == yesterdayStr {
				streak = 1
				lastDateStr = d
			} else {
				// No session today or yesterday, streak is broken
				return 0, nil
			}
		} else {
			lastDate, _ := time.Parse("2006-01-02", lastDateStr)
			expectedDateStr := lastDate.AddDate(0, 0, -1).Format("2006-01-02")
			if d == expectedDateStr {
				streak++
				lastDateStr = d
			} else {
				break
			}
		}
	}
	return streak, nil
}

// StartOrGetDailySession initializes or retrieves today's session record.
func (db *DB) StartOrGetDailySession(budget int) (int64, error) {
	todayStr := time.Now().Format("2006-01-02")
	var id int64
	err := db.Conn.QueryRow("SELECT id FROM daily_sessions WHERE session_date = ?", todayStr).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	// Insert new session
	res, err := db.Conn.Exec(`
		INSERT INTO daily_sessions (session_date, budget_minutes, items_reviewed, minutes_spent)
		VALUES (?, ?, 0, 0.0)
	`, todayStr, budget)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// LogSessionActivity logs active review metrics for the day.
func (db *DB) LogSessionActivity(minutesSpent float64, domain string, reviewsCount int) error {
	todayStr := time.Now().Format("2006-01-02")
	
	// Fetch current fields
	var currentDomainsStr sql.NullString
	var currentMinutes float64
	var currentReviews int

	err := db.Conn.QueryRow(`
		SELECT domains_touched, minutes_spent, items_reviewed 
		FROM daily_sessions WHERE session_date = ?
	`, todayStr).Scan(&currentDomainsStr, &currentMinutes, &currentReviews)
	if err != nil {
		return err
	}

	var domains []string
	if currentDomainsStr.Valid && currentDomainsStr.String != "" {
		json.Unmarshal([]byte(currentDomainsStr.String), &domains)
	}

	// Add domain if not present
	found := false
	for _, d := range domains {
		if d == domain {
			found = true
			break
		}
	}
	if !found {
		domains = append(domains, domain)
	}

	domainsJSON, _ := json.Marshal(domains)

	_, err = db.Conn.Exec(`
		UPDATE daily_sessions 
		SET domains_touched = ?, 
		    minutes_spent = ?, 
		    items_reviewed = ?, 
		    completed_at = CURRENT_TIMESTAMP
		WHERE session_date = ?
	`, string(domainsJSON), currentMinutes+minutesSpent, currentReviews+reviewsCount, todayStr)
	return err
}
