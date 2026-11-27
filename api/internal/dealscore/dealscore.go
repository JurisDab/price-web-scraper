package dealscore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	model      string
	httpClient *http.Client
}

func New() *Client {
	baseURL := os.Getenv("OLLAMA_URL")
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		model = "llama3.2:3b"
	}
	return &Client{
		baseURL:    baseURL,
		model:      model,
		httpClient: &http.Client{Timeout: 2 * time.Minute},
	}
}

type PricePoint struct {
	Price float64
	At    time.Time
}

type Verdict struct {
	Score   int
	Message string
}

type generateRequest struct {
	Model   string         `json:"model"`
	Prompt  string         `json:"prompt"`
	Stream  bool           `json:"stream"`
	Format  string         `json:"format"`
	Options map[string]any `json:"options"`
}

type generateResponse struct {
	Response string `json:"response"`
}

func (c *Client) Evaluate(ctx context.Context, history []PricePoint, newPrice float64) (Verdict, error) {
	body, err := json.Marshal(generateRequest{
		Model:   c.model,
		Prompt:  buildPrompt(history, newPrice),
		Stream:  false,
		Format:  "json",
		Options: map[string]any{"temperature": 0},
	})
	if err != nil {
		return Verdict{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return Verdict{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Verdict{}, fmt.Errorf("ollama request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Verdict{}, fmt.Errorf("ollama returned %d", resp.StatusCode)
	}

	var gen generateResponse
	if err := json.NewDecoder(resp.Body).Decode(&gen); err != nil {
		return Verdict{}, fmt.Errorf("decoding ollama response: %w", err)
	}

	return parseVerdict(gen.Response)
}

func buildPrompt(history []PricePoint, newPrice float64) string {
	var b strings.Builder
	b.WriteString("You judge whether a product's new price is a genuine deal, based on its price history.\n\n")
	b.WriteString("Price history in EUR, oldest first:\n")

	lowest := math.Inf(1)
	highest := math.Inf(-1)
	sum := 0.0
	for _, p := range history {
		fmt.Fprintf(&b, "%s: %.2f\n", p.At.Format("2006-01-02"), p.Price)
		lowest = math.Min(lowest, p.Price)
		highest = math.Max(highest, p.Price)
		sum += p.Price
	}

	fmt.Fprintf(&b, "\nNew price just observed: %.2f\n", newPrice)
	if len(history) > 0 {
		days := int(history[len(history)-1].At.Sub(history[0].At).Hours()/24) + 1
		fmt.Fprintf(&b, "Summary: %d observations over %d days, lowest %.2f, highest %.2f, average %.2f.\n",
			len(history), days, lowest, highest, sum/float64(len(history)))
	}

	b.WriteString("\nConsider how rare this price is historically, whether prices have been volatile ")
	b.WriteString("(a brief dip that may rebound) or stable, and how large the saving really is.\n")
	b.WriteString(`Reply with JSON only: {"score": S, "verdict": "V"} where S is an integer 0-100 `)
	b.WriteString("(0 = not a deal, 50 = ordinary discount, 100 = exceptional and historically rare) ")
	b.WriteString("and V is one short sentence of practical advice for a shopper.")
	return b.String()
}

func parseVerdict(raw string) (Verdict, error) {
	var out struct {
		Score   float64 `json:"score"`
		Verdict string  `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return Verdict{}, fmt.Errorf("model output was not the expected JSON: %w", err)
	}
	if strings.TrimSpace(out.Verdict) == "" {
		return Verdict{}, fmt.Errorf("model output had no verdict")
	}

	score := int(math.Round(out.Score))
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return Verdict{Score: score, Message: strings.TrimSpace(out.Verdict)}, nil
}
