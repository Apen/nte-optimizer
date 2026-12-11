package app

import "testing"

func TestPublicOptimizationMode(t *testing.T) {
	tests := []struct {
		request string
		want    string
	}{
		{request: "exact-score", want: "exact-score"},
		{request: "exact-objective", want: "exact-objective"},
		{request: "score", want: "fast-score"},
		{request: "fast", want: "fast"},
		{request: "beta", want: "beta"},
	}
	for _, test := range tests {
		plan, err := parseSearchPlan(test.request)
		if err != nil {
			t.Fatal(err)
		}
		if got := publicOptimizationMode(plan); got != test.want {
			t.Fatalf("publicOptimizationMode(%q) = %q, want %q", test.request, got, test.want)
		}
	}
}
