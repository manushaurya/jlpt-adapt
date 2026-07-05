package engine

import (
	"errors"
)

type HistoryPoint struct {
	Theta float64
	Days  float64 // Days offset from the first point
}

// LinearFit performs simple linear regression on history points.
// Returns slope (m) and intercept (c) for the line y = mx + c.
func LinearFit(points []HistoryPoint) (slope float64, intercept float64, err error) {
	n := len(points)
	if n < 2 {
		return 0, 0, errors.New("insufficient data points for linear regression")
	}

	var sumX, sumY, sumXY, sumXX float64
	for _, p := range points {
		sumX += p.Days
		sumY += p.Theta
		sumXY += p.Days * p.Theta
		sumXX += p.Days * p.Days
	}

	num := float64(n)*sumXY - sumX*sumY
	den := float64(n)*sumXX - sumX*sumX

	if den == 0 {
		return 0, 0, errors.New("flat slope or identical x-coordinates")
	}

	slope = num / den
	intercept = (sumY - slope*sumX) / float64(n)
	return slope, intercept, nil
}

// PredictDaysToThreshold calculates how many days from the last point until theta crosses targetTheta.
func PredictDaysToThreshold(slope, intercept, currentTheta, targetTheta float64, lastDay float64) (float64, error) {
	if slope <= 0 {
		return 0, errors.New("non-positive improvement velocity")
	}

	// targetTheta = slope * x + intercept  =>  x = (targetTheta - intercept) / slope
	targetDay := (targetTheta - intercept) / slope
	daysRemaining := targetDay - lastDay
	if daysRemaining < 0 {
		return 0, nil // Already achieved
	}
	return daysRemaining, nil
}

// CalculateItemVelocityWeeks estimates remaining weeks to reach level based on weekly mastery rate.
func CalculateItemVelocityWeeks(totalItems, masteredCount int, weeklyVelocity float64) float64 {
	if masteredCount >= totalItems {
		return 0.0
	}
	remaining := totalItems - masteredCount
	if weeklyVelocity <= 0 {
		// Conservative fallback if no historical progress exists
		weeklyVelocity = 5.0 
	}
	return float64(remaining) / weeklyVelocity
}
