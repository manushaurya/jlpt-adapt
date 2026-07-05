package engine

import (
	"jlpt-sensai/internal/db"
	"math"
	"math/rand"
	"time"
)

// TargetCIWidth is relaxed to 1.8 logits based on the EAP simulation results.
const TargetCIWidth = 1.8

// MaxItemsPerDomain is 15 items per domain for the placement test.
const MaxItemsPerDomain = 15

// SelectItem selects the item from the list of unused items whose difficulty is closest to the current theta estimate.
// To introduce variety, it randomly picks from candidates within a 0.1 logit threshold of the minimum distance.
func SelectItem(unusedItems []db.Item, currentTheta float64) db.Item {
	if len(unusedItems) == 0 {
		return db.Item{}
	}

	// 1. Find the minimum distance
	minDiff := math.MaxFloat64
	for _, item := range unusedItems {
		diff := math.Abs(item.DifficultyB - currentTheta)
		if diff < minDiff {
			minDiff = diff
		}
	}

	// 2. Collect all items within 0.1 logit of the minimum distance
	const threshold = 0.1
	var candidates []db.Item
	for _, item := range unusedItems {
		diff := math.Abs(item.DifficultyB - currentTheta)
		if diff <= minDiff+threshold {
			candidates = append(candidates, item)
		}
	}

	// 3. Randomly select from candidates
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	return candidates[r.Intn(len(candidates))]
}

// IsStoppingRuleMet checks if the EAP engine has sufficient confidence to stop testing the current domain.
func IsStoppingRuleMet(ciWidth float64, itemsAdministered int) bool {
	if itemsAdministered >= MaxItemsPerDomain {
		return true
	}
	if ciWidth < TargetCIWidth {
		return true
	}
	return false
}
