package dealscore

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Hits a real local Ollama, like the scraper's live-site tests: a mocked
// model would return whatever it was told to and prove nothing about the
// prompt. Skips when Ollama isn't running. Only the sentence is asserted
// — the score is computed in Go and covered by the deterministic tests.
func TestEvaluateAgainstLocalOllama(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live Ollama test in short mode")
	}

	c := New()
	if !ollamaReachable(c.baseURL) {
		t.Skipf("no Ollama at %s — start it and `ollama pull %s` to run this test", c.baseURL, c.model)
	}

	base := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

	// Compared at the end: an excellent price and a trivial one must not
	// yield the same sentence. Catches tone failures a keyword blocklist
	// misses, which is how "best deal you'll find" once passed for a 13.
	verdicts := map[string]string{}

	t.Run("all-time low is not described as having been cheaper", func(t *testing.T) {
		history := []PricePoint{
			{Price: 300.00, At: base},
			{Price: 300.00, At: base.AddDate(0, 0, 14)},
			{Price: 295.00, At: base.AddDate(0, 0, 28)},
			{Price: 300.00, At: base.AddDate(0, 0, 42)},
		}

		v, err := c.Evaluate(context.Background(), history, 142.99)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		t.Logf("score=%d verdict=%q", v.Score, v.Message)

		assertOwnWords(t, v.Message)
		verdicts["excellent"] = v.Message

		// The failure this redesign came from.
		lower := strings.ToLower(v.Message)
		for _, contradiction := range []string{
			"not the lowest",
			"been cheaper",
			"cheaper before",
			"has been lower",
		} {
			if strings.Contains(lower, contradiction) {
				t.Errorf("verdict contradicts the facts (this IS the cheapest ever): %q", v.Message)
			}
		}
	})

	t.Run("trivial dip gets a dismissive sentence", func(t *testing.T) {
		history := []PricePoint{
			{Price: 52.00, At: base},
			{Price: 49.99, At: base.AddDate(0, 0, 7)},
			{Price: 51.50, At: base.AddDate(0, 0, 14)},
			{Price: 49.99, At: base.AddDate(0, 0, 21)},
		}

		v, err := c.Evaluate(context.Background(), history, 49.50)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		t.Logf("score=%d verdict=%q", v.Score, v.Message)

		assertOwnWords(t, v.Message)
		verdicts["trivial"] = v.Message

		// A ~1% move shouldn't be sold to the shopper as a bargain.
		lower := strings.ToLower(v.Message)
		for _, oversell := range []string{"excellent", "exceptional", "incredible", "amazing", "best deal", "don't miss", "unmissable"} {
			if strings.Contains(lower, oversell) {
				t.Errorf("verdict oversells a ~1%% dip (score was %d): %q", v.Score, v.Message)
			}
		}
	})

	if excellent, trivial := verdicts["excellent"], verdicts["trivial"]; excellent != "" && trivial != "" {
		if excellent == trivial {
			t.Errorf("an excellent price and a trivial dip produced the same verdict, so the tone isn't tracking the score at all: %q", excellent)
		}
	}
}

// A weak model echoing the prompt's example once passed every
// assertion while judging nothing.
func assertOwnWords(t *testing.T, message string) {
	t.Helper()
	if message == exampleVerdict {
		t.Fatalf("model echoed the prompt's example instead of writing its own: %q", message)
	}
	if message == "" {
		t.Fatal("verdict was empty")
	}
}

func ollamaReachable(baseURL string) bool {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(baseURL + "/api/tags")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
