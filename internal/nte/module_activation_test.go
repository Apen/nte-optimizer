package nte

import (
	"encoding/json"
	"testing"
)

func TestModuleActivationPreservesRawStatsAndJSONRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		level, simulatedLevel int
		active                bool
	}{{0, 0, false}, {1, 0, true}, {20, 0, true}, {0, 20, true}} {
		module := Module{Level: tc.level, SimulatedMainStatLevel: tc.simulatedLevel, SubStats: []Stat{{PropertyID: "CritBase", Value: .03}}}
		if got := len(module.ActiveSubStats()); (got == 1) != tc.active {
			t.Fatalf("levels %d/%d: active substats = %d", tc.level, tc.simulatedLevel, got)
		}
		data, err := json.Marshal(module)
		if err != nil {
			t.Fatal(err)
		}
		var wire struct {
			SubStatsActive bool `json:"sub_stats_active"`
		}
		if err := json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		if wire.SubStatsActive != tc.active {
			t.Fatalf("levels %d/%d: activation flag = %v", tc.level, tc.simulatedLevel, wire.SubStatsActive)
		}
		var restored Module
		if err := json.Unmarshal(data, &restored); err != nil {
			t.Fatal(err)
		}
		if restored.Level != tc.level || restored.SimulatedMainStatLevel != tc.simulatedLevel || len(restored.SubStats) != 1 || restored.SubStats[0].Value != .03 {
			t.Fatalf("lost raw stats: %+v", restored)
		}
	}
}
