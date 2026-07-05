package engine

import (
	"math"
	"time"
)

type SRSState struct {
	EaseFactor   float64
	IntervalDays int
	Repetitions  int
	DueDate      time.Time
}

// EvaluateSM2 updates the SRS state based on the SuperMemo-2 algorithm.
// grade is an integer from 0 to 5:
// 5 - perfect response
// 4 - correct response after a hesitation
// 3 - correct response with serious difficulty
// 2 - incorrect response; where the correct one seemed easy to recall
// 1 - incorrect response; the correct one remembered
// 0 - complete blackout, box empty
func EvaluateSM2(state SRSState, grade int, now time.Time) SRSState {
	if grade < 0 {
		grade = 0
	} else if grade > 5 {
		grade = 5
	}

	next := state

	if grade >= 3 {
		// Correct response
		if next.Repetitions == 0 {
			next.IntervalDays = 1
		} else if next.Repetitions == 1 {
			next.IntervalDays = 6
		} else {
			next.IntervalDays = int(math.Round(float64(next.IntervalDays) * next.EaseFactor))
		}
		next.Repetitions++
	} else {
		// Incorrect response
		next.Repetitions = 0
		next.IntervalDays = 1
	}

	// Update Ease Factor: EF' = EF + (0.1 - (5 - q) * (0.08 + (5 - q) * 0.02))
	qFactor := float64(5 - grade)
	next.EaseFactor = next.EaseFactor + (0.1 - qFactor*(0.08+qFactor*0.02))
	if next.EaseFactor < 1.3 {
		next.EaseFactor = 1.3
	}

	// Calculate due date
	next.DueDate = now.AddDate(0, 0, next.IntervalDays)

	return next
}

// IsMastered returns true if the item has been reviewed enough times and has a sufficiently long interval.
func IsMastered(repetitions int, intervalDays int) bool {
	return repetitions >= 5 && intervalDays >= 21
}
