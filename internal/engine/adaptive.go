package engine

import (
	"jlpt-adapt/internal/db"
	"math"
	"math/rand"
	"sort"
	"time"
)

// TargetCIWidth is relaxed to 1.8 logits based on the EAP simulation results.
const TargetCIWidth = 1.8

// MaxItemsPerDomain is 15 items per domain for the placement test.
const MaxItemsPerDomain = 15

// SelectItem selects the item from the list of unused items whose difficulty is closest to the current theta estimate.
// To ensure variety, it sorts items by distance and randomly selects from the top 5 closest candidates.
func SelectItem(unusedItems []db.Item, currentTheta float64) db.Item {
	if len(unusedItems) == 0 {
		return db.Item{}
	}

	// Sort a copy of items by their distance to the current theta estimate
	items := make([]db.Item, len(unusedItems))
	copy(items, unusedItems)

	sort.Slice(items, func(i, j int) bool {
		diffI := math.Abs(items[i].DifficultyB - currentTheta)
		diffJ := math.Abs(items[j].DifficultyB - currentTheta)
		return diffI < diffJ
	})

	// Pick randomly from the top 5 closest candidates
	n := 5
	if len(items) < n {
		n = len(items)
	}

	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	return items[r.Intn(n)]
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
