package engine

import (
	"math"
)

const (
	ThetaMin  = -4.0
	ThetaMax  = 4.0
	ThetaStep = 0.1
	GridSize  = 81 // (-4.0 to 4.0 with step 0.1 has 81 points)
	GuessFloor = 0.25
)

// ThetaGrid is the 81-point grid from -4.0 to 4.0.
var ThetaGrid []float64

func init() {
	ThetaGrid = make([]float64, GridSize)
	for i := 0; i < GridSize; i++ {
		ThetaGrid[i] = ThetaMin + float64(i)*ThetaStep
	}
}

// NormalPDF calculates the value of the probability density function for N(mean, std)
func NormalPDF(x, mean, std float64) float64 {
	variance := std * std
	exponent := -0.5 * math.Pow(x-mean, 2) / variance
	return (1.0 / (std * math.Sqrt(2*math.Pi))) * math.Exp(exponent)
}

// InitializePrior creates a standard normal prior N(0, 1) normalized to sum to 1.0.
func InitializePrior() []float64 {
	prior := make([]float64, GridSize)
	var total float64
	for i, theta := range ThetaGrid {
		p := NormalPDF(theta, 0.0, 1.0)
		prior[i] = p
		total += p
	}
	for i := range prior {
		prior[i] /= total
	}
	return prior
}

// RaschProbability calculates P(correct | theta, b, c) under the 3PL model.
func RaschProbability(theta, b, c float64) float64 {
	exponent := -(theta - b)
	// Avoid overflow in exponential
	if exponent > 50 {
		return c
	} else if exponent < -50 {
		return 1.0
	}
	return c + (1.0-c)/(1.0+math.Exp(exponent))
}

// EstimateTheta calculates the EAP estimate (mean of the posterior distribution).
func EstimateTheta(posterior []float64) float64 {
	var estimate float64
	for i, theta := range ThetaGrid {
		estimate += theta * posterior[i]
	}
	return estimate
}

// GetCredibleInterval finds the narrowest interval containing >= targetMass (e.g. 0.90) of the posterior probability mass.
func GetCredibleInterval(posterior []float64, targetMass float64) (low float64, high float64, width float64) {
	n := len(ThetaGrid)
	bestWidth := math.MaxFloat64
	bestLow := ThetaGrid[0]
	bestHigh := ThetaGrid[n-1]

	for i := 0; i < n; i++ {
		currentSum := 0.0
		for j := i; j < n; j++ {
			currentSum += posterior[j]
			if currentSum >= targetMass {
				w := ThetaGrid[j] - ThetaGrid[i]
				if w < bestWidth {
					bestWidth = w
					bestLow = ThetaGrid[i]
					bestHigh = ThetaGrid[j]
				}
				break
			}
		}
	}
	return bestLow, bestHigh, bestWidth
}

// UpdatePosterior updates the prior array based on a single item response (correct/incorrect) and item difficulty b.
func UpdatePosterior(prior []float64, b float64, correct bool) []float64 {
	posterior := make([]float64, GridSize)
	var total float64
	for i, theta := range ThetaGrid {
		pCorrect := RaschProbability(theta, b, GuessFloor)
		likelihood := pCorrect
		if !correct {
			likelihood = 1.0 - pCorrect
		}
		posterior[i] = prior[i] * likelihood
		total += posterior[i]
	}

	if total == 0 {
		// Fallback to avoid division by zero
		return InitializePrior()
	}

	for i := range posterior {
		posterior[i] /= total
	}
	return posterior
}
