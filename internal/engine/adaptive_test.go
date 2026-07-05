package engine

import (
	"jlpt-sensai/internal/db"
	"testing"
)

func TestSelectItem(t *testing.T) {
	unused := []db.Item{
		{ID: 1, DifficultyB: -2.0},
		{ID: 2, DifficultyB: 0.0},
		{ID: 3, DifficultyB: 1.5},
	}

	// For estimated theta = -0.5, item 2 (difficulty 0.0) is the closest (diff = 0.5 vs 1.5 and 2.0)
	item := SelectItem(unused, -0.5)
	if item.ID != 2 {
		t.Errorf("Expected item ID 2, got %d", item.ID)
	}

	// For estimated theta = 1.0, item 3 (difficulty 1.5) is the closest
	item = SelectItem(unused, 1.0)
	if item.ID != 3 {
		t.Errorf("Expected item ID 3, got %d", item.ID)
	}
}

func TestIsStoppingRuleMet(t *testing.T) {
	// CI width not met, steps not met
	if IsStoppingRuleMet(2.0, 10) {
		t.Error("Expected false for CI width 2.0 and 10 items")
	}

	// CI width met, steps not met
	if !IsStoppingRuleMet(1.7, 10) {
		t.Error("Expected true for CI width 1.7 (which is < 1.8)")
	}

	// CI width not met, steps met
	if !IsStoppingRuleMet(2.0, 15) {
		t.Error("Expected true when MaxItemsPerDomain limit is reached")
	}
}
