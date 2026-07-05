package engine

import (
	"testing"
	"time"
)

func TestEvaluateSM2(t *testing.T) {
	now := time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC)
	initialState := SRSState{
		EaseFactor:   2.5,
		IntervalDays: 0,
		Repetitions:  0,
	}

	// 1. Correct answer, first time
	state1 := EvaluateSM2(initialState, 4, now)
	if state1.Repetitions != 1 {
		t.Errorf("Expected reps 1, got %d", state1.Repetitions)
	}
	if state1.IntervalDays != 1 {
		t.Errorf("Expected interval 1, got %d", state1.IntervalDays)
	}
	expectedDue1 := now.AddDate(0, 0, 1)
	if !state1.DueDate.Equal(expectedDue1) {
		t.Errorf("Expected due date %v, got %v", expectedDue1, state1.DueDate)
	}

	// 2. Correct answer, second time
	state2 := EvaluateSM2(state1, 5, now)
	if state2.Repetitions != 2 {
		t.Errorf("Expected reps 2, got %d", state2.Repetitions)
	}
	if state2.IntervalDays != 6 {
		t.Errorf("Expected interval 6, got %d", state2.IntervalDays)
	}

	// 3. Incorrect answer
	state3 := EvaluateSM2(state2, 1, now)
	if state3.Repetitions != 0 {
		t.Errorf("Expected reps 0 after failure, got %d", state3.Repetitions)
	}
	if state3.IntervalDays != 1 {
		t.Errorf("Expected interval 1 after failure, got %d", state3.IntervalDays)
	}
	if state3.EaseFactor >= state2.EaseFactor {
		t.Errorf("Expected ease factor to decrease after failure, got %f -> %f", state2.EaseFactor, state3.EaseFactor)
	}
}

func TestIsMastered(t *testing.T) {
	if IsMastered(4, 20) {
		t.Error("Should not be mastered with reps=4, interval=20")
	}
	if !IsMastered(5, 21) {
		t.Error("Should be mastered with reps=5, interval=21")
	}
}
