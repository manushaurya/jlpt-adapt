package handlers

import (
	"bytes"
	"encoding/json"
	"jlpt-sensai/internal/db"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSRSFlow(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open memory db: %v", err)
	}
	defer database.Close()

	// Seed items
	items := []db.Item{
		{Domain: "vocab", JLPTLevel: "N5", DifficultyB: -2.0, Content: db.ItemContent{Question: "Q1"}},
		{Domain: "vocab", JLPTLevel: "N4", DifficultyB: -1.0, Content: db.ItemContent{Question: "Q2"}},
	}
	if err := database.SeedItems(items); err != nil {
		t.Fatalf("Failed to seed items: %v", err)
	}

	// Prepare mock abilities
	_, err = database.Conn.Exec("INSERT INTO placement_sessions (id) VALUES (1)")
	if err != nil {
		t.Fatalf("Failed to insert session: %v", err)
	}
	_, err = database.Conn.Exec(`
		INSERT INTO domain_ability (session_id, domain, theta, credible_interval_low, credible_interval_high, items_administered)
		VALUES (1, 'vocab', -2.0, -3.0, -1.0, 10)
	`)
	if err != nil {
		t.Fatalf("Failed to insert domain ability: %v", err)
	}

	handler := &SRSHandler{DB: database}

	// 1. Seed
	reqSeed := SeedSRSRequest{SessionID: 1}
	bodySeed, _ := json.Marshal(reqSeed)
	req, _ := http.NewRequest("POST", "/srs/seed", bytes.NewBuffer(bodySeed))
	rr := httptest.NewRecorder()
	handler.Seed(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("Seed handler returned status %d: %s", rr.Code, rr.Body.String())
	}

	// 2. Stats
	reqStats, _ := http.NewRequest("GET", "/progress/vocab", nil)
	rrStats := httptest.NewRecorder()
	handler.Progress(rrStats, reqStats)
	if rrStats.Code != http.StatusOK {
		t.Errorf("Progress stats handler returned status %d: %s", rrStats.Code, rrStats.Body.String())
	}
	var stats map[string]interface{}
	json.Unmarshal(rrStats.Body.Bytes(), &stats)
	if stats["total_items"].(float64) == 0 {
		t.Error("Expected positive total items in statistics")
	}

	// 3. Due Items
	reqDue, _ := http.NewRequest("GET", "/review/due?domain=vocab", nil)
	rrDue := httptest.NewRecorder()
	handler.Due(rrDue, reqDue)
	if rrDue.Code != http.StatusOK {
		t.Errorf("Due handler returned status %d: %s", rrDue.Code, rrDue.Body.String())
	}
	var dueItems []db.ReviewItem
	json.Unmarshal(rrDue.Body.Bytes(), &dueItems)
	if len(dueItems) == 0 {
		t.Fatal("Expected due items to review")
	}

	// 4. Submit review (perfect grade = 5)
	reqSubmit := SubmitReviewRequest{
		UserItemID: dueItems[0].UserItemID,
		Correct:    true,
		Grade:      5,
	}
	bodySubmit, _ := json.Marshal(reqSubmit)
	reqSub, _ := http.NewRequest("POST", "/review/submit", bytes.NewBuffer(bodySubmit))
	rrSub := httptest.NewRecorder()
	handler.Submit(rrSub, reqSub)
	if rrSub.Code != http.StatusOK {
		t.Errorf("Submit handler returned status %d: %s", rrSub.Code, rrSub.Body.String())
	}

	// 5. Check Progress Directory list
	reqList, _ := http.NewRequest("GET", "/progress/vocab/items?status=learning", nil)
	rrList := httptest.NewRecorder()
	handler.Progress(rrList, reqList)
	if rrList.Code != http.StatusOK {
		t.Errorf("Progress items list returned status %d: %s", rrList.Code, rrList.Body.String())
	}
}
