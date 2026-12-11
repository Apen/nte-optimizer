package desktopreport

import "testing"

func TestPositiveWeightCount(t *testing.T) {
	weights := map[string]float64{"positive": 1, "zero": 0, "negative": -1}
	if got := positiveWeightCount(weights); got != 1 {
		t.Fatalf("positiveWeightCount() = %d, want 1", got)
	}
}
