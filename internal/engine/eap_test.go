package engine

import (
	"math"
	"testing"
)

func TestThetaGrid(t *testing.T) {
	if len(ThetaGrid) != GridSize {
		t.Errorf("Expected grid size %d, got %d", GridSize, len(ThetaGrid))
	}
	if math.Abs(ThetaGrid[0]-ThetaMin) > 1e-9 {
		t.Errorf("Expected min theta %f, got %f", ThetaMin, ThetaGrid[0])
	}
	if math.Abs(ThetaGrid[GridSize-1]-ThetaMax) > 1e-9 {
		t.Errorf("Expected max theta %f, got %f", ThetaMax, ThetaGrid[GridSize-1])
	}
}

func TestInitializePrior(t *testing.T) {
	prior := InitializePrior()
	if len(prior) != GridSize {
		t.Fatalf("Expected prior size %d, got %d", GridSize, len(prior))
	}
	var total float64
	for _, p := range prior {
		total += p
	}
	if math.Abs(total-1.0) > 1e-9 {
		t.Errorf("Expected prior to sum to 1.0, got %f", total)
	}
}

func TestUpdatePosterior(t *testing.T) {
	prior := InitializePrior()
	initialEst := EstimateTheta(prior)

	// Since standard normal is symmetric, the initial estimate should be very close to 0.0
	if math.Abs(initialEst) > 1e-9 {
		t.Errorf("Expected initial EAP estimate to be 0.0, got %f", initialEst)
	}

	// Update posterior with a correct answer on an item of difficulty 0.0
	postCorrect := UpdatePosterior(prior, 0.0, true)
	estCorrect := EstimateTheta(postCorrect)
	if estCorrect <= initialEst {
		t.Errorf("Expected estimate to increase after correct response, got %f -> %f", initialEst, estCorrect)
	}

	// Update posterior with an incorrect answer on an item of difficulty 0.0
	postIncorrect := UpdatePosterior(prior, 0.0, false)
	estIncorrect := EstimateTheta(postIncorrect)
	if estIncorrect >= initialEst {
		t.Errorf("Expected estimate to decrease after incorrect response, got %f -> %f", initialEst, estIncorrect)
	}
}

func TestGetCredibleInterval(t *testing.T) {
	prior := InitializePrior()
	low, high, width := GetCredibleInterval(prior, 0.90)
	if width <= 0 {
		t.Errorf("Expected positive width, got %f", width)
	}
	if low >= high {
		t.Errorf("Expected low < high, got %f >= %f", low, high)
	}
}
