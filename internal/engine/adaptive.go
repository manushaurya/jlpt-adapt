package engine

import (
	"jlpt-sensai/internal/db"
	"math"
)

// TargetCIWidth is relaxed to 1.8 logits based on the EAP simulation results.
const TargetCIWidth = 1.8

// MaxItemsPerDomain is 15 items per domain for the placement test.
const MaxItemsPerDomain = 15

// SelectItem selects the item from the list of unused items whose difficulty is closest to the current theta estimate.
func SelectItem(unusedItems []db.Item, currentTheta float64) db.Item {
	if len(unusedItems) == 0 {
		return db.Item{}
	}

	bestItem := unusedItems[0]
	minDiff := math.Abs(bestItem.DifficultyB - currentTheta)

	for _, item := range unusedItems[1:] {
		diff := math.Abs(item.DifficultyB - currentTheta)
		if diff < minDiff {
			minDiff = diff
			bestItem = item
		}
	}
	return bestItem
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
