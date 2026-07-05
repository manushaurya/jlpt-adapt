package db

import (
	"math"
	"testing"
)

func TestThetaHistoryDB(t *testing.T) {
	database, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open memory db: %v", err)
	}
	defer database.Close()

	domain := "vocab"

	// 1. Log some history points
	err = database.LogThetaHistory(domain, -2.0, "placement")
	if err != nil {
		t.Fatalf("LogThetaHistory failed: %v", err)
	}

	// Logging again on same day should update it
	err = database.LogThetaHistory(domain, -1.8, "placement")
	if err != nil {
		t.Fatalf("LogThetaHistory update failed: %v", err)
	}

	points, err := database.GetThetaHistory(domain)
	if err != nil {
		t.Fatalf("GetThetaHistory failed: %v", err)
	}

	if len(points) != 1 {
		t.Errorf("Expected 1 history point, got %d", len(points))
	}
	if math.Abs(points[0].Theta - -1.8) > 1e-9 {
		t.Errorf("Expected theta -1.8, got %f", points[0].Theta)
	}
}
