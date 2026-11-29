package dealscore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	model      string
	numGPU     int // -1 leaves the choice to Ollama
	httpClient *http.Client
}

func New() *Client {
	baseURL := os.Getenv("OLLAMA_URL")
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		// 3B is enough for writing one sentence, though it was hopeless
		// at producing the score itself.
		model = "llama3.2:3b"
	}

	// Unset leaves the choice to Ollama. 0 forces CPU, needed where a
	// mismatched CUDA build fails the request instead of falling back.
	numGPU := -1
	if raw := os.Getenv("OLLAMA_NUM_GPU"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			numGPU = n
		} else {
			log.Printf("dealscore: ignoring unparseable OLLAMA_NUM_GPU=%q", raw)
		}
	}

	return &Client{
		baseURL: baseURL,
		model:   model,
		numGPU:  numGPU,
		// The first call after startup also loads the model into memory,
		// which on CPU can take most of a minute by itself.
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
	analysis := Analyze(history, newPrice)

	// Scoring should be reproducible, not creative.
	options := map[string]any{"temperature": 0}
	if c.numGPU >= 0 {
		options["num_gpu"] = c.numGPU
	}

	body, err := json.Marshal(generateRequest{
		Model:   c.model,
		Prompt:  buildPrompt(analysis),
		Stream:  false,
		Format:  "json",
		Options: options,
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
		// Ollama puts the real cause in the body (a broken CUDA build,
		// a model that isn't pulled); the status alone says nothing.
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return Verdict{}, fmt.Errorf("ollama returned %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}

	var gen generateResponse
	if err := json.NewDecoder(resp.Body).Decode(&gen); err != nil {
		return Verdict{}, fmt.Errorf("decoding ollama response: %w", err)
	}

	message, err := parseVerdict(gen.Response)
	if err != nil {
		return Verdict{}, err
	}
	return Verdict{Score: analysis.Score, Message: message}, nil
}

// Any score in the reply is ignored; it's computed in Go.
func parseVerdict(raw string) (string, error) {
	var out struct {
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return "", fmt.Errorf("model output was not the expected JSON: %w", err)
	}

	verdict := strings.TrimSpace(out.Verdict)
	if verdict == "" {
		return "", fmt.Errorf("model output had no verdict")
	}
	return verdict, nil
}
