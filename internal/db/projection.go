package db

import (
	"database/sql"
	"errors"
	"time"
)

type HistoryPoint struct {
	Theta float64
	Days  float64
}

// LogThetaHistory adds a record of the user's estimated ability to the history.
func (db *DB) LogThetaHistory(domain string, theta float64, source string) error {
	todayStr := time.Now().Format("2006-01-02")
	
	// Avoid duplicate logs for the same day/domain/source to prevent skewing linear regression
	var count int
	err := db.Conn.QueryRow(`
		SELECT count(*) FROM theta_history 
		WHERE domain = ? AND recorded_at = ? AND source = ?
	`, domain, todayStr, source).Scan(&count)
	if err == nil && count > 0 {
		// Update instead
		_, err = db.Conn.Exec(`
			UPDATE theta_history SET theta = ?
			WHERE domain = ? AND recorded_at = ? AND source = ?
		`, theta, domain, todayStr, source)
		return err
	}

	_, err = db.Conn.Exec(`
		INSERT INTO theta_history (domain, theta, recorded_at, source)
		VALUES (?, ?, ?, ?)
	`, domain, theta, todayStr, source)
	return err
}

// GetThetaHistory returns the time-ordered theta history points for a domain.
func (db *DB) GetThetaHistory(domain string) ([]HistoryPoint, error) {
	rows, err := db.Conn.Query(`
		SELECT theta, recorded_at FROM theta_history 
		WHERE domain = ?
		ORDER BY recorded_at ASC
	`, domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var points []HistoryPoint
	var firstDate time.Time

	for rows.Next() {
		var theta float64
		var dateStr string
		if err := rows.Scan(&theta, &dateStr); err != nil {
			return nil, err
		}

		// Handle time suffix truncation if present
		if len(dateStr) > 10 {
			dateStr = dateStr[:10]
		}

		parsedDate, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			continue
		}

		if len(points) == 0 {
			firstDate = parsedDate
			points = append(points, HistoryPoint{Theta: theta, Days: 0.0})
		} else {
			days := parsedDate.Sub(firstDate).Hours() / 24.0
			points = append(points, HistoryPoint{Theta: theta, Days: days})
		}
	}

	return points, nil
}

// GetWeeklyMasteryVelocity computes the weekly rate at which items are mastered.
func (db *DB) GetWeeklyMasteryVelocity(domain string) (float64, error) {
	// Query how many items were first seen or mastered recently
	var count int
	err := db.Conn.QueryRow(`
		SELECT count(*) FROM review_state 
		WHERE domain = ? AND mastered = 1 AND last_reviewed >= date('now', '-7 days')
	`, domain).Scan(&count)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 5.0, nil
		}
		return 5.0, err
	}

	val := float64(count)
	if val <= 0 {
		return 5.0, nil // default fallback velocity
	}
	return val, nil
}
