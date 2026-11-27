package dealscore

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Integration test against a real local Ollama, in the same spirit as the
// scraper's live-site tests: a mocked model would return whatever we told
// it to and prove nothing about whether the prompt actually produces a
// usable sentence. Skips (not fails) when Ollama isn't running, since
// it's an optional local dependency.
//
// The score is not asserted here — it's computed in Go and covered by the
// deterministic tests. What's checked is the part the model owns: that it
// writes its own sentence, and that the sentence doesn't contradict the
// facts it was given.
func TestEvaluateAgainstLocalOllama(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live Ollama test in short mode")
	}

	c := New()
	if !ollamaReachable(c.baseURL) {
		t.Skipf("no Ollama at %s — start it and `ollama pull %s` to run this test", c.baseURL, c.model)
	}

	base := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

	// Collected across subtests: an excellent price and a trivial one
	// must not produce the same sentence. Checking the two against each
	// other catches tone failures that no keyword list reliably does —
	// the model once sold a 13/100 price as "Absolutely the best deal
	// you'll find", wording that slipped past a blocklist entirely.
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

		// The failure this whole redesign came from: the model told the
		// user a genuine all-time low was "not the lowest price seen".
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

// assertOwnWords guards against a false pass: a weak model may echo the
// prompt's example instead of writing anything. That once produced an
// identical verdict for every case while the assertions still passed.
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
