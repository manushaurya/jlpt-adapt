package handlers

import (
	"encoding/json"
	"fmt"
	"jlpt-sensai/internal/db"
	"jlpt-sensai/internal/engine"
	"math"
	"net/http"
	"strings"
)

type ProjectionHandler struct {
	DB *db.DB
}

type ProjectionResponse struct {
	Domain                    string  `json:"domain"`
	CurrentTheta              float64 `json:"current_theta"`
	WeeksToN3                 float64 `json:"weeks_to_n3"` // 0.0 if already achieved or calculation not possible
	WeeksToN2                 float64 `json:"weeks_to_n2"`
	WeeksRemainingByVelocity  float64 `json:"weeks_remaining_by_velocity"`
	TotalItems                int     `json:"total_items"`
	MasteredCount             int     `json:"mastered_count"`
	WeeklyMasteryVelocity     float64 `json:"weekly_mastery_velocity"`
}

func (h *ProjectionHandler) GetProjection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Path parsing: /projection/{domain}
	pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(pathParts) < 2 {
		http.Error(w, "Missing domain in path", http.StatusBadRequest)
		return
	}
	domain := pathParts[1]
	if domain != "kana" && domain != "vocab" && domain != "kanji" && domain != "grammar" {
		http.Error(w, "Invalid domain", http.StatusBadRequest)
		return
	}

	// 1. Load database history points
	dbPoints, err := h.DB.GetThetaHistory(domain)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to load theta history: %v", err), http.StatusInternalServerError)
		return
	}

	// Find current theta
	var currentTheta float64
	if len(dbPoints) > 0 {
		currentTheta = dbPoints[len(dbPoints)-1].Theta
	} else {
		// Default to base entry point
		currentTheta = -1.0
	}

	// 2. Perform Linear Regression fit if we have enough points
	var weeksToN3 float64
	var weeksToN2 float64

	if len(dbPoints) >= 2 {
		var engPoints []engine.HistoryPoint
		for _, p := range dbPoints {
			engPoints = append(engPoints, engine.HistoryPoint{Theta: p.Theta, Days: p.Days})
		}

		slope, intercept, err := engine.LinearFit(engPoints)
		if err == nil {
			lastDay := engPoints[len(engPoints)-1].Days
			
			// N3 threshold = 0.0
			daysToN3, errN3 := engine.PredictDaysToThreshold(slope, intercept, currentTheta, 0.0, lastDay)
			if errN3 == nil {
				weeksToN3 = daysToN3 / 7.0
			}

			// N2 threshold = 1.0
			daysToN2, errN2 := engine.PredictDaysToThreshold(slope, intercept, currentTheta, 1.0, lastDay)
			if errN2 == nil {
				weeksToN2 = daysToN2 / 7.0
			}
		}
	}

	// 3. Load item statistics
	totalItems := 0
	err = h.DB.Conn.QueryRow("SELECT count(*) FROM items WHERE domain = ?", domain).Scan(&totalItems)
	if err != nil {
		http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		return
	}

	masteredCount := 0
	err = h.DB.Conn.QueryRow("SELECT count(*) FROM review_state WHERE domain = ? AND mastered = 1", domain).Scan(&masteredCount)
	if err != nil {
		http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		return
	}

	weeklyVelocity, err := h.DB.GetWeeklyMasteryVelocity(domain)
	if err != nil {
		weeklyVelocity = 5.0
	}

	weeksRemainingByVelocity := engine.CalculateItemVelocityWeeks(totalItems, masteredCount, weeklyVelocity)

	resp := ProjectionResponse{
		Domain:                    domain,
		CurrentTheta:              currentTheta,
		WeeksToN3:                 math.Max(0, weeksToN3),
		WeeksToN2:                 math.Max(0, weeksToN2),
		WeeksRemainingByVelocity:  weeksRemainingByVelocity,
		TotalItems:                totalItems,
		MasteredCount:             masteredCount,
		WeeklyMasteryVelocity:     weeklyVelocity,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (h *ProjectionHandler) AssembleMock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	level := r.URL.Query().Get("level")
	if level != "N5" && level != "N4" && level != "N3" && level != "N2" {
		http.Error(w, "Invalid or missing level parameter (N5, N4, N3, N2 required)", http.StatusBadRequest)
		return
	}

	// Assemble: 10 Vocab, 10 Kanji, 10 Grammar (total 30 items) of the selected level
	// If N5, we can also include some Kana items
	domains := []string{"vocab", "kanji", "grammar"}
	var examItems []db.Item

	for _, domain := range domains {
		rows, err := h.DB.Conn.Query(`
			SELECT id, domain, content, jlpt_level, difficulty_b 
			FROM items 
			WHERE domain = ? AND jlpt_level = ?
			ORDER BY random()
			LIMIT 10
		`, domain, level)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to fetch mock exam items: %v", err), http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		for rows.Next() {
			var item db.Item
			var contentStr string
			if err := rows.Scan(&item.ID, &item.Domain, &contentStr, &item.JLPTLevel, &item.DifficultyB); err != nil {
				http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
				return
			}
			json.Unmarshal([]byte(contentStr), &item.Content)
			examItems = append(examItems, item)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(examItems)
}
