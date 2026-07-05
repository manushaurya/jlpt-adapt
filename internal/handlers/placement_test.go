package handlers

import (
	"bytes"
	"encoding/json"
	"jlpt-sensai/internal/db"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlacementFlow(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open memory db: %v", err)
	}
	defer database.Close()

	// Seed items for vocab, kanji, and grammar
	items := []db.Item{
		{
			Domain:      "vocab",
			JLPTLevel:   "N5",
			DifficultyB: -2.0,
			Content: db.ItemContent{
				Question:     "Word 1",
				Choices:      []string{"a", "b", "c", "d"},
				CorrectIndex: 0,
			},
		},
		{
			Domain:      "vocab",
			JLPTLevel:   "N4",
			DifficultyB: -1.0,
			Content: db.ItemContent{
				Question:     "Word 2",
				Choices:      []string{"a", "b", "c", "d"},
				CorrectIndex: 1,
			},
		},
		{
			Domain:      "kanji",
			JLPTLevel:   "N5",
			DifficultyB: -2.0,
			Content: db.ItemContent{
				Question:     "Kanji 1",
				Choices:      []string{"a", "b", "c", "d"},
				CorrectIndex: 0,
			},
		},
		{
			Domain:      "grammar",
			JLPTLevel:   "N5",
			DifficultyB: -2.0,
			Content: db.ItemContent{
				Question:     "Grammar 1",
				Choices:      []string{"a", "b", "c", "d"},
				CorrectIndex: 0,
			},
		},
	}

	err = database.SeedItems(items)
	if err != nil {
		t.Fatalf("Failed to seed items: %v", err)
	}

	handler := &PlacementHandler{DB: database}

	// 1. Test POST /placement/start
	reqStart := StartRequest{ExpectedLevel: "N4"}
	bodyStart, _ := json.Marshal(reqStart)
	req, _ := http.NewRequest("POST", "/placement/start", bytes.NewBuffer(bodyStart))
	rr := httptest.NewRecorder()

	handler.Start(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("Start handler returned status %d: %s", rr.Code, rr.Body.String())
	}

	var startResp StartResponse
	json.Unmarshal(rr.Body.Bytes(), &startResp)
	if startResp.SessionID == 0 {
		t.Error("Expected valid SessionID")
	}
	if startResp.Domain != "vocab" {
		t.Errorf("Expected first domain to be 'vocab', got '%s'", startResp.Domain)
	}
	if startResp.Item.ID == 0 {
		t.Error("Expected valid seeded Item in response")
	}

	// 2. Test POST /placement/vocab/answer
	reqAnswer := AnswerRequest{
		SessionID:   startResp.SessionID,
		ItemID:      startResp.Item.ID,
		ChoiceIndex: startResp.Item.Content.CorrectIndex, // correct answer
	}
	bodyAnswer, _ := json.Marshal(reqAnswer)
	req2, _ := http.NewRequest("POST", "/placement/vocab/answer", bytes.NewBuffer(bodyAnswer))
	rr2 := httptest.NewRecorder()

	handler.Answer(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Errorf("Answer handler returned status %d: %s", rr2.Code, rr2.Body.String())
	}

	var answerResp AnswerResponse
	json.Unmarshal(rr2.Body.Bytes(), &answerResp)
	if !answerResp.Correct {
		t.Error("Expected response to be marked correct")
	}

	// Since we only seeded 2 vocab items, let's complete the second vocab item to see if it finishes the vocab domain
	var remainingItemID int64
	if startResp.Item.ID == 1 {
		remainingItemID = 2
	} else {
		remainingItemID = 1
	}

	reqAnswer2 := AnswerRequest{
		SessionID:   startResp.SessionID,
		ItemID:      remainingItemID,
		ChoiceIndex: 0, // incorrect answer
	}
	bodyAnswer2, _ := json.Marshal(reqAnswer2)
	req3, _ := http.NewRequest("POST", "/placement/vocab/answer", bytes.NewBuffer(bodyAnswer2))
	rr3 := httptest.NewRecorder()

	handler.Answer(rr3, req3)
	if rr3.Code != http.StatusOK {
		t.Fatalf("Second answer handler returned status %d: %s", rr3.Code, rr3.Body.String())
	}

	var answerResp2 AnswerResponse
	json.Unmarshal(rr3.Body.Bytes(), &answerResp2)
	if !answerResp2.DomainFinished {
		t.Error("Expected vocab domain to be finished since we ran out of items")
	}
	if answerResp2.NextDomain != "kanji" {
		t.Errorf("Expected next domain to be 'kanji', got '%s'", answerResp2.NextDomain)
	}
	if answerResp2.NextItem == nil || answerResp2.NextItem.ID != 3 {
		t.Errorf("Expected next item to be kanji item (ID 3)")
	}

	// Answer the Kanji item to finish the Kanji domain
	reqAnswerKanji := AnswerRequest{
		SessionID:   startResp.SessionID,
		ItemID:      3,
		ChoiceIndex: 0,
	}
	bodyAnswerKanji, _ := json.Marshal(reqAnswerKanji)
	req4, _ := http.NewRequest("POST", "/placement/kanji/answer", bytes.NewBuffer(bodyAnswerKanji))
	rr4 := httptest.NewRecorder()

	handler.Answer(rr4, req4)
	var answerRespKanji AnswerResponse
	json.Unmarshal(rr4.Body.Bytes(), &answerRespKanji)
	if !answerRespKanji.DomainFinished || answerRespKanji.NextDomain != "grammar" {
		t.Error("Expected kanji domain to finish and transition to grammar")
	}

	// Answer the Grammar item to finish the session
	reqAnswerGrammar := AnswerRequest{
		SessionID:   startResp.SessionID,
		ItemID:      4,
		ChoiceIndex: 0,
	}
	bodyAnswerGrammar, _ := json.Marshal(reqAnswerGrammar)
	req5, _ := http.NewRequest("POST", "/placement/grammar/answer", bytes.NewBuffer(bodyAnswerGrammar))
	rr5 := httptest.NewRecorder()

	handler.Answer(rr5, req5)
	var answerRespGrammar AnswerResponse
	json.Unmarshal(rr5.Body.Bytes(), &answerRespGrammar)
	if !answerRespGrammar.FinishedAll {
		t.Error("Expected session to complete entirely")
	}

	// 3. Test GET /placement/{session_id}/result
	reqResult, _ := http.NewRequest("GET", "/placement/1/result", nil)
	rrResult := httptest.NewRecorder()

	handler.Result(rrResult, reqResult)
	if rrResult.Code != http.StatusOK {
		t.Errorf("Result handler returned status %d: %s", rrResult.Code, rrResult.Body.String())
	}

	var resultResp SessionResultResponse
	json.Unmarshal(rrResult.Body.Bytes(), &resultResp)
	if len(resultResp.Results) != 3 {
		t.Errorf("Expected 3 domain results, got %d", len(resultResp.Results))
	}

	vocabRes, ok := resultResp.Results["vocab"]
	if !ok {
		t.Error("Expected vocab results")
	}
	if vocabRes.ItemsAdministered != 2 {
		t.Errorf("Expected 2 items administered, got %d", vocabRes.ItemsAdministered)
	}
}
