package monitoring

import "testing"

func TestDescribeCron(t *testing.T) {
	for expression, want := range map[string]string{
		"* * * * *":    "Every minute",
		"*/5 * * * *":  "Every 5 minutes",
		"7 * * * *":    "Hourly at :07",
		"0 6 * * *":    "Daily at 06:00 UTC",
		"30 4 * * 1":   "Mondays at 04:30 UTC",
		"0 0 1 * *":    "0 0 1 * *",
		"0 9-17 * * *": "0 9-17 * * *",
	} {
		if got := describeCron(expression); got != want {
			t.Errorf("describeCron(%q) = %q, want %q", expression, got, want)
		}
	}
}
