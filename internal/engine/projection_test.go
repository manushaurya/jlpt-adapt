package engine

import (
	"math"
	"testing"
)

func TestLinearFitAndPrediction(t *testing.T) {
	// Fit line: y = 0.5 * x - 2.0
	points := []HistoryPoint{
		{Theta: -2.0, Days: 0},
		{Theta: -1.5, Days: 1},
		{Theta: -1.0, Days: 2},
		{Theta: -0.5, Days: 3},
	}

	slope, intercept, err := LinearFit(points)
	if err != nil {
		t.Fatalf("LinearFit failed: %v", err)
	}

	if math.Abs(slope-0.5) > 1e-9 {
		t.Errorf("Expected slope 0.5, got %f", slope)
	}
	if math.Abs(intercept - -2.0) > 1e-9 {
		t.Errorf("Expected intercept -2.0, got %f", intercept)
	}

	// Target: theta = 0.0 (N3). Intercept = -2.0, Slope = 0.5.
	// 0.0 = 0.5 * x - 2.0  =>  x = 4.
	// Last day of points was 3. So days remaining to threshold should be 1.
	days, err := PredictDaysToThreshold(slope, intercept, -0.5, 0.0, 3)
	if err != nil {
		t.Fatalf("PredictDaysToThreshold failed: %v", err)
	}
	if math.Abs(days-1.0) > 1e-9 {
		t.Errorf("Expected 1.0 day remaining, got %f", days)
	}
}

func TestCalculateItemVelocityWeeks(t *testing.T) {
	// 20 total items, 10 mastered, velocity = 5 per week
	// Weeks remaining = (20 - 10) / 5 = 2 weeks
	weeks := CalculateItemVelocityWeeks(20, 10, 5.0)
	if math.Abs(weeks-2.0) > 1e-9 {
		t.Errorf("Expected 2.0 weeks, got %f", weeks)
	}
}
