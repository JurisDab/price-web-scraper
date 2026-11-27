package dealscore

import (
	"strings"
	"testing"
	"time"
)

func TestParseVerdict(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{
			name: "well formed",
			raw:  `{"verdict": "Historically rare price, worth buying now."}`,
			want: "Historically rare price, worth buying now.",
		},
		{
			name: "surrounding whitespace is trimmed",
			raw:  `{"verdict": "  Ordinary discount.  "}`,
			want: "Ordinary discount.",
		},
		{
			// A score in the reply is ignored rather than trusted: it is
			// computed in Go, and models were unreliable at producing it.
			name: "stray score field is ignored",
			raw:  `{"score": 999, "verdict": "Good price."}`,
			want: "Good price.",
		},
		{
			name:    "prose instead of JSON",
			raw:     "This looks like a pretty good deal to me!",
			wantErr: true,
		},
		{
			name:    "empty response",
			raw:     "",
			wantErr: true,
		},
		{
			name:    "missing verdict",
			raw:     `{"score": 90}`,
			wantErr: true,
		},
		{
			name:    "blank verdict",
			raw:     `{"verdict": "   "}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseVerdict(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("verdict = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestScoreBands(t *testing.T) {
	tests := []struct {
		name           string
		dropPct        float64
		isCheapestEver bool
		wantMin        int
		wantMax        int
	}{
		{name: "price went up", dropPct: -10, wantMin: 0, wantMax: 0},
		{name: "unchanged", dropPct: 0, wantMin: 0, wantMax: 5},
		{name: "trivial 1% dip", dropPct: 1, wantMin: 0, wantMax: 15},
		{
			// The headline fix: a new low that is only pocket change
			// below the average must not read as an exceptional deal.
			name:           "trivial dip that is also a new low",
			dropPct:        1,
			isCheapestEver: true,
			wantMin:        0,
			wantMax:        15,
		},
		{name: "moderate 15% drop", dropPct: 15, wantMin: 40, wantMax: 65},
		{name: "major 52% drop", dropPct: 52, wantMin: 70, wantMax: 85},
		{
			name:           "major drop that is also a new low",
			dropPct:        52,
			isCheapestEver: true,
			wantMin:        85,
			wantMax:        100,
		},
		{name: "absurd drop stays within range", dropPct: 99, isCheapestEver: true, wantMin: 85, wantMax: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scoreFor(tt.dropPct, tt.isCheapestEver)
			if got < tt.wantMin || got > tt.wantMax {
				t.Errorf("scoreFor(%.0f%%, cheapestEver=%v) = %d, want %d-%d",
					tt.dropPct, tt.isCheapestEver, got, tt.wantMin, tt.wantMax)
			}
		})
	}
}

func TestScoreIsMonotonic(t *testing.T) {
	// A bigger drop must never score lower than a smaller one — the
	// property the LLM-scored version kept violating.
	previous := -1
	for dropPct := -20.0; dropPct <= 80.0; dropPct += 0.5 {
		got := scoreFor(dropPct, false)
		if got < previous {
			t.Fatalf("score fell from %d to %d at a %.1f%% drop", previous, got, dropPct)
		}
		previous = got
	}
}

func TestAnalyze(t *testing.T) {
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	history := []PricePoint{
		{Price: 300.00, At: base},
		{Price: 250.00, At: base.AddDate(0, 0, 9)},
	}

	a := Analyze(history, 142.99)

	if !a.HasHistory {
		t.Error("HasHistory = false, want true")
	}
	if a.Average != 275.00 {
		t.Errorf("Average = %.2f, want 275.00", a.Average)
	}
	if a.Lowest != 250.00 {
		t.Errorf("Lowest = %.2f, want 250.00", a.Lowest)
	}
	if a.Highest != 300.00 {
		t.Errorf("Highest = %.2f, want 300.00", a.Highest)
	}
	if a.PreviousPrice != 250.00 {
		t.Errorf("PreviousPrice = %.2f, want 250.00 (the most recent, not the first)", a.PreviousPrice)
	}
	if a.Days != 10 {
		t.Errorf("Days = %d, want 10", a.Days)
	}
	if !a.IsCheapestEver {
		t.Error("IsCheapestEver = false, want true")
	}
	if got := int(a.DropVsAveragePct); got != 48 {
		t.Errorf("DropVsAveragePct = %.1f, want ~48", a.DropVsAveragePct)
	}
	if a.Score < 85 {
		t.Errorf("Score = %d, want >= 85 for a 48%% drop that is also an all-time low", a.Score)
	}
}

func TestAnalyzeWithNoHistory(t *testing.T) {
	a := Analyze(nil, 99.99)

	if a.HasHistory {
		t.Error("HasHistory = true, want false")
	}
	if a.Score != scoreNoHistory {
		t.Errorf("Score = %d, want %d when there is nothing to compare against", a.Score, scoreNoHistory)
	}
}

func TestBuildPromptStatesFactsItMustNotContradict(t *testing.T) {
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	history := []PricePoint{
		{Price: 300.00, At: base},
		{Price: 250.00, At: base.AddDate(0, 0, 9)},
	}

	prompt := buildPrompt(Analyze(history, 142.99))

	for _, want := range []string{
		"New price: 142.99 EUR",
		"Average price over 10 days (2 observations): 275.00 EUR",
		"48% CHEAPER",
		// Without this the model claimed "not the lowest price seen"
		// about an actual all-time low.
		"No lower price has been recorded before",
		"Never say it has been cheaper before",
		// A 48% drop on an all-time low scores high, so the sentence
		// must be told to sound like it.
		"TONE: enthusiastic",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q\n\nprompt was:\n%s", want, prompt)
		}
	}
}

func TestBuildPromptWhenNotCheapestEver(t *testing.T) {
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	history := []PricePoint{
		{Price: 100.00, At: base},
		{Price: 60.00, At: base.AddDate(0, 0, 7)},
		{Price: 95.00, At: base.AddDate(0, 0, 14)},
	}

	prompt := buildPrompt(Analyze(history, 80.00))

	if !strings.Contains(prompt, "cheapest ever recorded is 60.00") {
		t.Errorf("prompt should state the real low:\n%s", prompt)
	}
	if !strings.Contains(prompt, "Never claim this is the lowest price ever") {
		t.Errorf("prompt should forbid the all-time-low claim:\n%s", prompt)
	}
}

func TestToneTracksScore(t *testing.T) {
	// The tone is stated outright rather than inferred from the number:
	// handed just "rated 13 out of 100", the model wrote "Absolutely the
	// best deal you'll find" — the same sentence it gave a 97.
	tests := []struct {
		name     string
		analysis Analysis
		want     string
	}{
		{
			name:     "high score is enthusiastic",
			analysis: Analysis{HasHistory: true, Score: 90},
			want:     "TONE: enthusiastic",
		},
		{
			name:     "middling score is measured",
			analysis: Analysis{HasHistory: true, Score: 55},
			want:     "TONE: measured",
		},
		{
			name:     "low score is discouraging",
			analysis: Analysis{HasHistory: true, Score: 13},
			want:     "TONE: discouraging",
		},
		{
			name:     "no history is neutral",
			analysis: Analysis{HasHistory: false, Score: scoreNoHistory},
			want:     "TONE: neutral",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toneInstruction(tt.analysis)
			if !strings.HasPrefix(got, tt.want) {
				t.Errorf("toneInstruction for score %d = %q, want it to start with %q",
					tt.analysis.Score, got, tt.want)
			}
		})
	}
}

func TestLowScoreNeverAsksForPraise(t *testing.T) {
	// A barely-lower price is still technically a record low, and that
	// fact alone was enough to make the model rave about it. The low
	// score must win over the all-time-low framing.
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	history := []PricePoint{
		{Price: 52.00, At: base},
		{Price: 49.99, At: base.AddDate(0, 0, 7)},
		{Price: 51.50, At: base.AddDate(0, 0, 14)},
		{Price: 49.99, At: base.AddDate(0, 0, 21)},
	}

	a := Analyze(history, 49.50)
	if !a.IsCheapestEver {
		t.Fatal("test setup: 49.50 should be the cheapest ever recorded here")
	}
	if a.Score >= 40 {
		t.Errorf("Score = %d, want under 40 for a ~3%% move", a.Score)
	}

	prompt := buildPrompt(a)
	if !strings.Contains(prompt, "TONE: discouraging") {
		t.Errorf("a trivial dip should ask for a discouraging tone despite being a record low:\n%s", prompt)
	}
}

func TestBuildPromptWithNoHistory(t *testing.T) {
	prompt := buildPrompt(Analyze(nil, 99.99))

	if !strings.Contains(prompt, "no price history") {
		t.Errorf("prompt should say there is no history:\n%s", prompt)
	}
	// An empty history once produced "lowest +Inf" from math on an
	// empty slice.
	if strings.Contains(prompt, "Inf") {
		t.Errorf("prompt contains an infinity from empty-history math:\n%s", prompt)
	}
}
