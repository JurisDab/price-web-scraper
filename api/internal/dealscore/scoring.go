package dealscore

import (
	"fmt"
	"math"
	"strings"
)

// Scoring is done here rather than by the model, which proved unreliable
// at it — see "Deal score" in the README.
const (
	triviallySmallDropPct = 5.0
	majorDropPct          = 25.0
	cheapestEverBonus     = 15
	scoreNoHistory        = 50
)

// Analysis is every number the score depends on, plus the score itself.
type Analysis struct {
	NewPrice      float64
	PreviousPrice float64
	Average       float64
	Lowest        float64
	Highest       float64
	Observations  int
	Days          int

	DropVsAveragePct float64
	IsCheapestEver   bool
	HasHistory       bool

	Score int
}

func Analyze(history []PricePoint, newPrice float64) Analysis {
	a := Analysis{NewPrice: newPrice, Observations: len(history)}

	if len(history) == 0 {
		a.Score = scoreNoHistory
		return a
	}

	a.HasHistory = true
	a.Lowest = math.Inf(1)
	a.Highest = math.Inf(-1)
	sum := 0.0
	for _, p := range history {
		a.Lowest = math.Min(a.Lowest, p.Price)
		a.Highest = math.Max(a.Highest, p.Price)
		sum += p.Price
	}
	a.Average = sum / float64(len(history))
	a.PreviousPrice = history[len(history)-1].Price
	a.Days = int(history[len(history)-1].At.Sub(history[0].At).Hours()/24) + 1
	a.IsCheapestEver = newPrice <= a.Lowest

	if a.Average > 0 {
		a.DropVsAveragePct = (a.Average - newPrice) / a.Average * 100
	}
	a.Score = scoreFor(a.DropVsAveragePct, a.IsCheapestEver)
	return a
}

// The cheapest-ever bonus deliberately skips a trivial drop: shaving a
// cent off a price that bounces around anyway is noise, even though it
// technically sets a new low.
func scoreFor(dropVsAveragePct float64, isCheapestEver bool) int {
	var score float64

	switch {
	case dropVsAveragePct < triviallySmallDropPct:
		// Includes prices at or above the average, which floor at 0.
		score = scale(dropVsAveragePct, 0, triviallySmallDropPct, 0, 25)
		return clamp(int(math.Round(score)))
	case dropVsAveragePct < majorDropPct:
		score = scale(dropVsAveragePct, triviallySmallDropPct, majorDropPct, 40, 65)
	default:
		// Beyond a 60% drop there is nothing left to distinguish, so the
		// top of the band is reached there rather than at 100%.
		score = scale(dropVsAveragePct, majorDropPct, 60, 70, 85)
	}

	if isCheapestEver {
		score += cheapestEverBonus
	}
	return clamp(int(math.Round(score)))
}

func scale(v, inLow, inHigh, outLow, outHigh float64) float64 {
	if inHigh <= inLow {
		return outLow
	}
	ratio := (v - inLow) / (inHigh - inLow)
	ratio = math.Max(0, math.Min(1, ratio))
	return outLow + ratio*(outHigh-outLow)
}

func clamp(score int) int {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

// buildPrompt asks only for the sentence; the score is already decided.
// Comparisons are stated in words so the model never derives one itself.
func buildPrompt(a Analysis) string {
	var b strings.Builder

	b.WriteString("You write one short sentence of advice for a shopper about a product's new price.\n\n")
	b.WriteString("FACTS — these are correct. Never contradict them:\n")
	fmt.Fprintf(&b, "- New price: %.2f EUR\n", a.NewPrice)

	if !a.HasHistory {
		b.WriteString("- There is no price history for this product yet.\n\n")
		b.WriteString(toneInstruction(a))
		b.WriteString("\n\n")
		b.WriteString(responseFormat)
		return b.String()
	}

	fmt.Fprintf(&b, "- Previous price: %.2f EUR (the new price is %s)\n", a.PreviousPrice, describeChange(a.NewPrice, a.PreviousPrice))
	fmt.Fprintf(&b, "- Average price over %d days (%d observations): %.2f EUR (the new price is %s)\n",
		a.Days, a.Observations, a.Average, describeChange(a.NewPrice, a.Average))
	fmt.Fprintf(&b, "- Highest price ever recorded: %.2f EUR\n", a.Highest)

	if a.IsCheapestEver {
		fmt.Fprintf(&b, "- No lower price has been recorded before; the previous lowest was %.2f EUR.\n", a.Lowest)
		b.WriteString("  Never say it has been cheaper before, because it has not.\n")
	} else {
		fmt.Fprintf(&b, "- It has been cheaper before: the cheapest ever recorded is %.2f EUR.\n", a.Lowest)
		b.WriteString("  Never claim this is the lowest price ever, because it is not.\n")
	}

	b.WriteString("\n")
	b.WriteString(toneInstruction(a))
	b.WriteString("\nDo not mention any rating or number score — the shopper can already see it.\n\n")
	b.WriteString(responseFormat)
	return b.String()
}

// Handed only the score, models inferred the tone backwards — a 13 got
// the same rave as a 97 — so it's stated outright instead.
func toneInstruction(a Analysis) string {
	if !a.HasHistory {
		return "TONE: neutral. Say there is not enough price history yet to judge whether this price is good."
	}

	switch {
	case a.Score >= 80:
		return "TONE: enthusiastic. This is an excellent price and the shopper should be encouraged to buy now."
	case a.Score >= 40:
		return "TONE: measured. This is a real but ordinary discount — worth noting, not remarkable. " +
			"Do not call it the best deal, excellent, or unmissable."
	default:
		return "TONE: discouraging. This is NOT a good deal; the price has barely moved and the shopper should wait. " +
			"Do not praise the price, and do not encourage buying now."
	}
}

// Filled in rather than a placeholder: given {"verdict": "V"}, a model
// returned a verdict of literally "V". Shared with the live test, which
// fails if the model copies it back instead of writing its own.
const exampleVerdict = "A solid discount, though it has been cheaper before."

var responseFormat = fmt.Sprintf(`Reply with JSON only, no other text, in exactly this shape:
{"verdict": %q}

Write your own sentence. Do not copy the example.`, exampleVerdict)

func describeChange(newPrice, reference float64) string {
	if reference <= 0 {
		return "not comparable"
	}
	diffPct := (reference - newPrice) / reference * 100
	switch {
	case diffPct >= 0.5:
		return fmt.Sprintf("%.0f%% CHEAPER", diffPct)
	case diffPct <= -0.5:
		return fmt.Sprintf("%.0f%% MORE EXPENSIVE", -diffPct)
	default:
		return "about the same"
	}
}
