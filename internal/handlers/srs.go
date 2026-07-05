package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"jlpt-sensai/internal/db"
	"jlpt-sensai/internal/engine"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type SRSHandler struct {
	DB *db.DB
}

type SeedSRSRequest struct {
	SessionID int64 `json:"session_id"`
}

type SubmitReviewRequest struct {
	UserItemID int64 `json:"user_item_id"`
	Correct    bool  `json:"correct"`
	Grade      int   `json:"grade"` // 0 to 5
}

type StartSessionRequest struct {
	BudgetMinutes int `json:"budget_minutes"`
}

type LogSessionRequest struct {
	MinutesSpent float64 `json:"minutes_spent"`
	Domain       string  `json:"domain"`
	ReviewsCount int     `json:"reviews_count"`
}

func (h *SRSHandler) Seed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SeedSRSRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	err := h.DB.SeedSRSQueue(req.SessionID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to seed queue: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "SRS queue seeded successfully",
	})
}

func (h *SRSHandler) Due(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	domain := r.URL.Query().Get("domain")
	if domain != "kana" && domain != "vocab" && domain != "kanji" && domain != "grammar" {
		http.Error(w, "Invalid or missing domain parameter", http.StatusBadRequest)
		return
	}

	items, err := h.DB.GetDueItems(domain)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to fetch due reviews: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *SRSHandler) Submit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SubmitReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// 1. Fetch current review state
	var item db.ReviewItem
	err := h.DB.Conn.QueryRow(`
		SELECT ease_factor, interval_days, repetitions
		FROM review_state WHERE user_item_id = ?
	`, req.UserItemID).Scan(&item.EaseFactor, &item.IntervalDays, &item.Repetitions)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Review item not found", http.StatusNotFound)
		} else {
			http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		}
		return
	}

	// 2. Perform SM-2 update
	state := engine.SRSState{
		EaseFactor:   item.EaseFactor,
		IntervalDays: item.IntervalDays,
		Repetitions:  item.Repetitions,
	}

	updated := engine.EvaluateSM2(state, req.Grade, time.Now())
	mastered := engine.IsMastered(updated.Repetitions, updated.IntervalDays)

	// 3. Save back to DB
	dueDateStr := updated.DueDate.Format("2006-01-02")
	_, err = h.DB.Conn.Exec(`
		UPDATE review_state 
		SET ease_factor = ?, 
		    interval_days = ?, 
		    repetitions = ?, 
		    due_date = ?, 
		    last_reviewed = CURRENT_DATE,
		    mastered = ?
		WHERE user_item_id = ?
	`, updated.EaseFactor, updated.IntervalDays, updated.Repetitions, dueDateStr, mastered, req.UserItemID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to update review state: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":       true,
		"ease_factor":   updated.EaseFactor,
		"interval_days": updated.IntervalDays,
		"repetitions":   updated.Repetitions,
		"due_date":      dueDateStr,
		"mastered":      mastered,
	})
}

func (h *SRSHandler) Progress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Path parsing: /progress/{domain} or /progress/{domain}/items
	pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(pathParts) < 2 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}

	domain := pathParts[1]
	if domain != "kana" && domain != "vocab" && domain != "kanji" && domain != "grammar" {
		http.Error(w, "Invalid domain", http.StatusBadRequest)
		return
	}

	if len(pathParts) == 3 && pathParts[2] == "items" {
		// Paginated items directory endpoint
		status := r.URL.Query().Get("status")
		if status != "mastered" && status != "learning" {
			status = "learning"
		}
		level := r.URL.Query().Get("level") // optional

		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 20
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if offset < 0 {
			offset = 0
		}

		items, err := h.DB.GetReviewItemsByStatus(domain, level, status, limit, offset)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to fetch progress items: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(items)
		return
	}

	// High-level statistics endpoint
	total, mastered, learning, due, err := h.DB.GetSRSStats(domain)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to fetch progress statistics: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"domain":         domain,
		"total_items":    total,
		"mastered_count": mastered,
		"learning_count": learning,
		"due_today":      due,
	})
}

func (h *SRSHandler) Streak(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	streak, err := h.DB.GetStreakInfo()
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to fetch streak info: %v", err), http.StatusInternalServerError)
		return
	}

	todayStr := time.Now().Format("2006-01-02")
	var isCompleted bool
	err = h.DB.Conn.QueryRow("SELECT (completed_at IS NOT NULL) FROM daily_sessions WHERE session_date = ?", todayStr).Scan(&isCompleted)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"streak_days":      streak,
		"today_completed":  isCompleted,
	})
}

func (h *SRSHandler) StartSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req StartSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if req.BudgetMinutes <= 0 {
		req.BudgetMinutes = 15 // default budget
	}

	id, err := h.DB.StartOrGetDailySession(req.BudgetMinutes)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to start daily session: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":    true,
		"session_id": id,
	})
}

func (h *SRSHandler) LogSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req LogSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	err := h.DB.LogSessionActivity(req.MinutesSpent, req.Domain, req.ReviewsCount)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to log session: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
	})
}
