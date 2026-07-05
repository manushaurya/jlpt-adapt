package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"jlpt-sensai/internal/db"
	"jlpt-sensai/internal/engine"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type PlacementHandler struct {
	DB *db.DB
}

type StartRequest struct {
	ExpectedLevel string `json:"expected_level"` // e.g. "N5", "N4", "N3", "N2"
}

type StartResponse struct {
	SessionID int64       `json:"session_id"`
	Domain    string      `json:"domain"`
	Item      db.Item     `json:"item"`
	IsStart   bool        `json:"is_start"`
}

type AnswerRequest struct {
	SessionID   int64 `json:"session_id"`
	ItemID      int64 `json:"item_id"`
	ChoiceIndex int   `json:"choice_index"`
}

type AnswerResponse struct {
	SessionID      int64        `json:"session_id"`
	Correct        bool         `json:"correct"`
	DomainFinished bool         `json:"domain_finished"`
	NextDomain     string       `json:"next_domain,omitempty"`
	NextItem       *db.Item     `json:"next_item,omitempty"`
	FinishedAll    bool         `json:"finished_all"`
}

type DomainResult struct {
	Theta               float64 `json:"theta"`
	CredibleIntervalLow float64 `json:"credible_interval_low"`
	CredibleIntervalHigh float64 `json:"credible_interval_high"`
	LevelLabel          string  `json:"level_label"`
	DistanceToN3        float64 `json:"distance_to_n3"`
	ItemsAdministered   int     `json:"items_administered"`
}

type SessionResultResponse struct {
	SessionID   int64                   `json:"session_id"`
	CompletedAt *time.Time              `json:"completed_at,omitempty"`
	Results     map[string]DomainResult `json:"results"`
}

func getInitialTheta(level string) float64 {
	switch strings.ToUpper(level) {
	case "N5":
		return -2.0
	case "N4":
		return -1.0
	case "N3":
		return 0.0
	case "N2":
		return 1.0
	default:
		return -1.0 // default to N4 entry point
	}
}

func getLevelLabel(theta float64) string {
	if theta < -1.5 {
		return "N5 range"
	} else if theta < -0.5 {
		return "N4 range"
	} else if theta < 0.5 {
		return "N3 range"
	} else if theta < 1.5 {
		return "N2 range"
	}
	return "Above N2"
}

func (h *PlacementHandler) Start(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req StartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && r.ContentLength > 0 {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Create session
	var sessionID int64
	err := h.DB.Conn.QueryRow("INSERT INTO placement_sessions DEFAULT VALUES RETURNING id").Scan(&sessionID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to create session: %v", err), http.StatusInternalServerError)
		return
	}

	firstDomain := "vocab"
	if strings.ToUpper(req.ExpectedLevel) == "N5" {
		firstDomain = "kana"
	}
	initialTheta := getInitialTheta(req.ExpectedLevel)

	// Fetch unused items for this domain
	unused, err := h.DB.GetUnusedItemsForSession(sessionID, firstDomain)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to fetch items: %v", err), http.StatusInternalServerError)
		return
	}
	if len(unused) == 0 {
		http.Error(w, "No items seeded for domain "+firstDomain, http.StatusInternalServerError)
		return
	}

	// Select first item adaptive to the initial theta guess
	firstItem := engine.SelectItem(unused, initialTheta)

	resp := StartResponse{
		SessionID: sessionID,
		Domain:    firstDomain,
		Item:      firstItem,
		IsStart:   true,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (h *PlacementHandler) Answer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract domain from URL path (e.g. /placement/vocab/answer)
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

	var req AnswerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// 1. Fetch the item
	var item db.Item
	var contentStr string
	err := h.DB.Conn.QueryRow(`
		SELECT id, domain, content, jlpt_level, difficulty_b 
		FROM items WHERE id = ?
	`, req.ItemID).Scan(&item.ID, &item.Domain, &contentStr, &item.JLPTLevel, &item.DifficultyB)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Item not found", http.StatusNotFound)
		} else {
			http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		}
		return
	}
	if err := json.Unmarshal([]byte(contentStr), &item.Content); err != nil {
		http.Error(w, "Error parsing item content", http.StatusInternalServerError)
		return
	}

	// 2. Validate session exists
	var startedAt time.Time
	var completedAt sql.NullTime
	err = h.DB.Conn.QueryRow("SELECT started_at, completed_at FROM placement_sessions WHERE id = ?", req.SessionID).Scan(&startedAt, &completedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Session not found", http.StatusNotFound)
		} else {
			http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		}
		return
	}
	if completedAt.Valid {
		http.Error(w, "Session already completed", http.StatusBadRequest)
		return
	}

	// 3. Score correctness
	isCorrect := req.ChoiceIndex == item.Content.CorrectIndex

	// 4. Retrieve all previous responses for this session and domain to calculate the updated posterior
	rows, err := h.DB.Conn.Query(`
		SELECT r.correct, i.difficulty_b 
		FROM placement_responses r
		JOIN items i ON r.item_id = i.id
		WHERE r.session_id = ? AND r.domain = ?
		ORDER BY r.ts ASC
	`, req.SessionID, domain)
	if err != nil {
		http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	posterior := engine.InitializePrior()
	itemsCount := 0

	for rows.Next() {
		var prevCorrect bool
		var prevDifficulty float64
		if err := rows.Scan(&prevCorrect, &prevDifficulty); err != nil {
			http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
			return
		}
		posterior = engine.UpdatePosterior(posterior, prevDifficulty, prevCorrect)
		itemsCount++
	}

	// Apply current answer to the posterior
	posterior = engine.UpdatePosterior(posterior, item.DifficultyB, isCorrect)
	itemsCount++
	currentTheta := engine.EstimateTheta(posterior)

	// Save response
	_, err = h.DB.Conn.Exec(`
		INSERT INTO placement_responses (session_id, domain, item_id, correct, theta_estimate_after)
		VALUES (?, ?, ?, ?, ?)
	`, req.SessionID, domain, req.ItemID, isCorrect, currentTheta)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to save response: %v", err), http.StatusInternalServerError)
		return
	}

	low, high, width := engine.GetCredibleInterval(posterior, 0.90)

	// Check stopping criteria
	domainFinished := engine.IsStoppingRuleMet(width, itemsCount)

	var nextDomain string
	var nextItem *db.Item
	var finishedAll bool

	if domainFinished {
		// Save ability results for this domain
		_, err = h.DB.Conn.Exec(`
			INSERT INTO domain_ability (session_id, domain, theta, credible_interval_low, credible_interval_high, items_administered)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(session_id, domain) DO UPDATE SET
				theta = excluded.theta,
				credible_interval_low = excluded.credible_interval_low,
				credible_interval_high = excluded.credible_interval_high,
				items_administered = excluded.items_administered,
				last_updated = CURRENT_TIMESTAMP
		`, req.SessionID, domain, currentTheta, low, high, itemsCount)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to save domain ability: %v", err), http.StatusInternalServerError)
			return
		}

		_ = h.DB.LogThetaHistory(domain, currentTheta, "placement")

		// Move to next domain
		switch domain {
		case "kana":
			nextDomain = "vocab"
		case "vocab":
			nextDomain = "kanji"
		case "kanji":
			nextDomain = "grammar"
		case "grammar":
			finishedAll = true
		}

		if finishedAll {
			// Mark session as complete
			_, err = h.DB.Conn.Exec("UPDATE placement_sessions SET completed_at = CURRENT_TIMESTAMP WHERE id = ?", req.SessionID)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to close session: %v", err), http.StatusInternalServerError)
				return
			}
		} else {
			// Get first item for next domain
			unusedNext, err := h.DB.GetUnusedItemsForSession(req.SessionID, nextDomain)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to fetch items for next domain: %v", err), http.StatusInternalServerError)
				return
			}
			if len(unusedNext) == 0 {
				http.Error(w, "No items seeded for domain "+nextDomain, http.StatusInternalServerError)
				return
			}
			// Start next domain adaptive selection at 0.0 or the current overall theta if they correlates, 
			// let's start at a neutral 0.0 or carry over current domain theta as prior info
			// Let's carry over the currentTheta as a warm start since vocab, kanji and grammar are highly correlated!
			selectedNext := engine.SelectItem(unusedNext, currentTheta)
			nextItem = &selectedNext
		}
	} else {
		// Fetch unused items to continue current domain
		unused, err := h.DB.GetUnusedItemsForSession(req.SessionID, domain)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to fetch next items: %v", err), http.StatusInternalServerError)
			return
		}
		if len(unused) == 0 {
			// Out of items, force finish
			domainFinished = true
			// Recurse domain finishing logic
			// Save ability
			_, err = h.DB.Conn.Exec(`
				INSERT INTO domain_ability (session_id, domain, theta, credible_interval_low, credible_interval_high, items_administered)
				VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT(session_id, domain) DO UPDATE SET
					theta = excluded.theta,
					credible_interval_low = excluded.credible_interval_low,
					credible_interval_high = excluded.credible_interval_high,
					items_administered = excluded.items_administered,
					last_updated = CURRENT_TIMESTAMP
			`, req.SessionID, domain, currentTheta, low, high, itemsCount)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to save domain ability: %v", err), http.StatusInternalServerError)
				return
			}

			_ = h.DB.LogThetaHistory(domain, currentTheta, "placement")

			switch domain {
			case "kana":
				nextDomain = "vocab"
			case "vocab":
				nextDomain = "kanji"
			case "kanji":
				nextDomain = "grammar"
			case "grammar":
				finishedAll = true
			}

			if finishedAll {
				_, err = h.DB.Conn.Exec("UPDATE placement_sessions SET completed_at = CURRENT_TIMESTAMP WHERE id = ?", req.SessionID)
				if err != nil {
					http.Error(w, fmt.Sprintf("Failed to close session: %v", err), http.StatusInternalServerError)
					return
				}
			} else {
				unusedNext, err := h.DB.GetUnusedItemsForSession(req.SessionID, nextDomain)
				if err != nil || len(unusedNext) == 0 {
					http.Error(w, "Failed to load next domain items", http.StatusInternalServerError)
					return
				}
				selectedNext := engine.SelectItem(unusedNext, currentTheta)
				nextItem = &selectedNext
			}
		} else {
			selectedNext := engine.SelectItem(unused, currentTheta)
			nextItem = &selectedNext
		}
	}

	resp := AnswerResponse{
		SessionID:      req.SessionID,
		Correct:        isCorrect,
		DomainFinished: domainFinished,
		NextDomain:     nextDomain,
		NextItem:       nextItem,
		FinishedAll:    finishedAll,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (h *PlacementHandler) Result(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Path parameter: /placement/{session_id}/result
	pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(pathParts) < 3 {
		http.Error(w, "Missing session ID", http.StatusBadRequest)
		return
	}

	sessionID, err := strconv.ParseInt(pathParts[1], 10, 64)
	if err != nil {
		http.Error(w, "Invalid session ID", http.StatusBadRequest)
		return
	}

	var completedAt sql.NullTime
	err = h.DB.Conn.QueryRow("SELECT completed_at FROM placement_sessions WHERE id = ?", sessionID).Scan(&completedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Session not found", http.StatusNotFound)
		} else {
			http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		}
		return
	}

	rows, err := h.DB.Conn.Query(`
		SELECT domain, theta, credible_interval_low, credible_interval_high, items_administered 
		FROM domain_ability 
		WHERE session_id = ?
	`, sessionID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	results := make(map[string]DomainResult)
	for rows.Next() {
		var domain string
		var res DomainResult
		err := rows.Scan(&domain, &res.Theta, &res.CredibleIntervalLow, &res.CredibleIntervalHigh, &res.ItemsAdministered)
		if err != nil {
			http.Error(w, fmt.Sprintf("Database error: %v", err), http.StatusInternalServerError)
			return
		}
		res.LevelLabel = getLevelLabel(res.Theta)
		// N3 is theta = 0.0, so distance to N3 = 0.0 - theta
		res.DistanceToN3 = math.Max(0, 0.0-res.Theta)
		results[domain] = res
	}

	var compTime *time.Time
	if completedAt.Valid {
		compTime = &completedAt.Time
	}

	resp := SessionResultResponse{
		SessionID:   sessionID,
		CompletedAt: compTime,
		Results:     results,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
