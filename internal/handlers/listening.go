package handlers

import (
	"encoding/json"
	"fmt"
	"jlpt-adapt/internal/db"
	"jlpt-adapt/internal/engine"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

type ListeningHandler struct {
	DB *db.DB
}

type DownloadRequest struct {
	Level string `json:"level"` // e.g. "N5", "N4", "N3", "N2"
}

type ImportRequest struct {
	Words []string `json:"words"`
}

type AudioItem struct {
	ID          int64    `json:"id"`
	AudioPath   string   `json:"audio_path"`
	Transcript  string   `json:"transcript"`
	Translation string   `json:"translation"`
	Level       string   `json:"level"`
	Choices     []string `json:"choices"`     // Multiple-choice words heard
	Answers     []string `json:"answers"`     // The correct subset of choices
	Meanings    []string `json:"meanings"`    // Definitions for answers
}

func (h *ListeningHandler) Download(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req DownloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	level := strings.ToUpper(req.Level)
	if level != "N5" && level != "N4" && level != "N3" && level != "N2" {
		http.Error(w, "Invalid level specification", http.StatusBadRequest)
		return
	}

	// Use your public repo for downloads
	repoURL := "https://github.com/manushaurya/jlpt-adapt"
	err := engine.DownloadAndExtractPack(h.DB.Conn, level, repoURL)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed downloading package: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "success", "message": "Listening pack successfully downloaded and seeded"})
}

func (h *ListeningHandler) Next(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	level := strings.ToUpper(r.URL.Query().Get("level"))
	if level == "" {
		level = "N5"
	}

	// 1. Fetch a random audio item from the pool for the target level
	row := h.DB.Conn.QueryRow(`
		SELECT id, audio_filename, transcript, english_translation, jlpt_level 
		FROM audio_pool 
		WHERE jlpt_level = ? 
		ORDER BY RANDOM() 
		LIMIT 1
	`, level)

	var item AudioItem
	err := row.Scan(&item.ID, &item.AudioPath, &item.Transcript, &item.Translation, &item.Level)
	if err != nil {
		// Return 404 if no audio clips are downloaded yet for this level
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "No audio clips found. Please download the listening package for this level first.",
		})
		return
	}

	// 2. Locate vocabulary words in the transcript using the items table
	// We scan the local database for vocabulary matching this level.
	rows, err := h.DB.Conn.Query(`
		SELECT id, content 
		FROM items 
		WHERE domain = 'vocab' AND jlpt_level = ?
	`, level)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type dbVocab struct {
		Word    string
		Meaning string
	}

	var allVocab []dbVocab
	var correctVocab []dbVocab

	for rows.Next() {
		var id int64
		var contentStr string
		if err := rows.Scan(&id, &contentStr); err != nil {
			continue
		}

		var c struct {
			Question string   `json:"question"`
			Choices  []string `json:"choices"`
			CorrIdx  int      `json:"correct_index"`
		}
		if err := json.Unmarshal([]byte(contentStr), &c); err != nil {
			continue
		}

		// Extract the keyword inside brackets, e.g. 「食べる」
		parts := strings.Split(c.Question, "「")
		if len(parts) > 1 {
			subparts := strings.Split(parts[1], "」")
			if len(subparts) > 0 {
				word := subparts[0]
				meaning := c.Choices[c.CorrIdx]
				vocab := dbVocab{Word: word, Meaning: meaning}
				allVocab = append(allVocab, vocab)

				// If the word matches a substring in the audio transcript, it was spoken!
				if strings.Contains(item.Transcript, word) {
					correctVocab = append(correctVocab, vocab)
				}
			}
		}
	}

	// 3. Build choices list: Correct words + Distractor words
	var choiceSet = make(map[string]bool)
	var answers []string
	var meanings []string

	for _, cv := range correctVocab {
		choiceSet[cv.Word] = true
		answers = append(answers, cv.Word)
		meanings = append(meanings, fmt.Sprintf("%s: %s", cv.Word, cv.Meaning))
	}

	// Gather up to 5 incorrect distractors
	rand.Seed(time.Now().UnixNano())
	rand.Shuffle(len(allVocab), func(i, j int) {
		allVocab[i], allVocab[j] = allVocab[j], allVocab[i]
	})

	for _, v := range allVocab {
		if len(choiceSet) >= 8 {
			break
		}
		if !choiceSet[v.Word] {
			choiceSet[v.Word] = true
		}
	}

	// Convert map keys to slice
	var choices []string
	for k := range choiceSet {
		choices = append(choices, k)
	}

	// Shuffle final choices
	rand.Shuffle(len(choices), func(i, j int) {
		choices[i], choices[j] = choices[j], choices[i]
	})

	item.Choices = choices
	item.Answers = answers
	item.Meanings = meanings

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *ListeningHandler) Import(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if len(req.Words) == 0 {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "success", "imported": "0"})
		return
	}

	tx, err := h.DB.Conn.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	importedCount := 0

	for _, word := range req.Words {
		// Find matching item_id in items database
		var itemID int64
		// Content matches query contains the word 「word」
		likePattern := "%「" + word + "」%"
		err := tx.QueryRow(`
			SELECT id 
			FROM items 
			WHERE domain = 'vocab' AND content LIKE ? 
			LIMIT 1
		`, likePattern).Scan(&itemID)
		if err != nil {
			continue // Skip if word doesn't match any database item
		}

		// Insert or ignore into review_state
		_, err = tx.Exec(`
			INSERT OR IGNORE INTO review_state (item_id, domain, due_date)
			VALUES (?, 'vocab', CURRENT_DATE)
		`, itemID)
		if err == nil {
			importedCount++
		}
	}

	if err = tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "success",
		"imported": importedCount,
	})
}
