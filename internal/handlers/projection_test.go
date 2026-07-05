package handlers

import (
	"encoding/json"
	"jlpt-sensai/internal/db"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProjectionAndMockHandlers(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open memory db: %v", err)
	}
	defer database.Close()

	// Seed items
	items := []db.Item{
		{Domain: "vocab", JLPTLevel: "N5", DifficultyB: -2.0, Content: db.ItemContent{Question: "Q1"}},
		{Domain: "kanji", JLPTLevel: "N5", DifficultyB: -2.0, Content: db.ItemContent{Question: "Q2"}},
		{Domain: "grammar", JLPTLevel: "N5", DifficultyB: -2.0, Content: db.ItemContent{Question: "Q3"}},
	}
	if err := database.SeedItems(items); err != nil {
		t.Fatalf("Failed to seed items: %v", err)
	}

	handler := &ProjectionHandler{DB: database}

	// 1. Test GET /projection/vocab
	reqProj, _ := http.NewRequest("GET", "/projection/vocab", nil)
	rrProj := httptest.NewRecorder()
	handler.GetProjection(rrProj, reqProj)
	if rrProj.Code != http.StatusOK {
		t.Errorf("GetProjection returned status %d: %s", rrProj.Code, rrProj.Body.String())
	}
	var projResp ProjectionResponse
	json.Unmarshal(rrProj.Body.Bytes(), &projResp)
	if projResp.Domain != "vocab" {
		t.Errorf("Expected domain 'vocab', got '%s'", projResp.Domain)
	}
	if projResp.TotalItems != 1 {
		t.Errorf("Expected 1 total item, got %d", projResp.TotalItems)
	}

	// 2. Test GET /mock/assemble
	reqMock, _ := http.NewRequest("GET", "/mock/assemble?level=N5", nil)
	rrMock := httptest.NewRecorder()
	handler.AssembleMock(rrMock, reqMock)
	if rrMock.Code != http.StatusOK {
		t.Errorf("AssembleMock returned status %d: %s", rrMock.Code, rrMock.Body.String())
	}
}
