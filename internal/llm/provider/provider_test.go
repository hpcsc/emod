//go:build unit

package provider_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/anthropic"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/llm/openai"
	"github.com/hpcsc/emod/internal/llm/provider"
	"github.com/stretchr/testify/require"
)

type arrival struct {
	Path   string
	Header string
	Model  string
	Effort string
}

type gateway struct {
	server *httptest.Server

	mu       sync.Mutex
	arrivals []arrival
}

func newGateway(t *testing.T, keyHeader string, effortOf func(body map[string]any) string, answer map[string]any) *gateway {
	t.Helper()

	g := &gateway{}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		model, _ := body["model"].(string)

		g.mu.Lock()
		g.arrivals = append(g.arrivals, arrival{Path: r.URL.Path, Header: r.Header.Get(keyHeader), Model: model, Effort: effortOf(body)})
		g.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(g.server.Close)

	return g
}

func newMessagesGateway(t *testing.T, text string, inputTokens, outputTokens int) *gateway {
	t.Helper()

	effortOf := func(body map[string]any) string {
		output, _ := body["output_config"].(map[string]any)
		effort, _ := output["effort"].(string)
		return effort
	}
	return newGateway(t, "X-Api-Key", effortOf, map[string]any{
		"id":          "msg_test",
		"type":        "message",
		"role":        "assistant",
		"model":       "claude-opus-5-5",
		"content":     []map[string]any{{"type": "text", "text": text}},
		"stop_reason": "end_turn",
		"usage":       map[string]any{"input_tokens": inputTokens, "output_tokens": outputTokens},
	})
}

func newChatGateway(t *testing.T, text string, inputTokens, outputTokens int) *gateway {
	t.Helper()

	effortOf := func(body map[string]any) string {
		effort, _ := body["reasoning_effort"].(string)
		return effort
	}
	return newGateway(t, "Authorization", effortOf, map[string]any{
		"id":      "chatcmpl-test",
		"object":  "chat.completion",
		"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": text}, "finish_reason": "stop"}},
		"usage":   map[string]any{"prompt_tokens": inputTokens, "completion_tokens": outputTokens},
	})
}

type heldGateway struct {
	server *httptest.Server

	arrived chan struct{}
	ended   chan struct{}

	mu       sync.Mutex
	arrivals int
}

func newHeldGateway(t *testing.T) *heldGateway {
	t.Helper()

	g := &heldGateway{arrived: make(chan struct{}), ended: make(chan struct{})}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)

		g.mu.Lock()
		g.arrivals++
		first := g.arrivals == 1
		g.mu.Unlock()
		if !first {
			return
		}

		close(g.arrived)
		<-r.Context().Done()
		close(g.ended)
	}))
	t.Cleanup(g.server.Close)

	return g
}

func (g *heldGateway) arrivalCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.arrivals
}

func cancelHeldGenerate(model llm.Model, gateway *heldGateway) error {
	ctx, cancel := context.WithCancel(context.Background())
	answered := make(chan error, 1)
	go func() {
		_, err := model.Generate(ctx, hello())
		answered <- err
	}()

	<-gateway.arrived
	cancel()
	<-gateway.ended
	return <-answered
}

func hello() llm.GenerateRequest {
	return llm.GenerateRequest{Messages: []llm.Message{{Role: "user", Content: "Say hello."}}}
}

func TestConnect(t *testing.T) {
	t.Run("anthropic", func(t *testing.T) {
		t.Run("sends the request to the endpoint of the configuration with its key, its model and its effort", func(t *testing.T) {
			gateway := newMessagesGateway(t, "Hello.", 1200, 300)
			cfg := config.Config{
				Provider:     config.ProviderAnthropic,
				Model:        "claude-opus-5-5",
				CheapModel:   "claude-haiku-5-5",
				Effort:       llm.EffortHigh,
				Endpoint:     gateway.server.URL,
				APIKey:       "anthropic-api-key",
				APIKeySource: "ANTHROPIC_API_KEY",
			}

			model, err := provider.Connect(context.Background(), cfg)
			require.NoError(t, err)
			answer, err := model.Generate(context.Background(), hello())

			require.NoError(t, err)
			require.Equal(t, llm.Response{Text: "Hello.", Usage: llm.Usage{InputTokens: 1200, OutputTokens: 300}}, answer)
			require.Equal(t, []arrival{{Path: "/v1/messages", Header: "anthropic-api-key", Model: "claude-opus-5-5", Effort: "high"}}, gateway.arrivals)
		})

		t.Run("gives the adapter the cheap model of the configuration", func(t *testing.T) {
			gateway := newMessagesGateway(t, "Hello.", 10, 5)
			cfg := config.Config{Provider: config.ProviderAnthropic, Model: "claude-opus-5-5", CheapModel: "claude-haiku-5-5", Endpoint: gateway.server.URL, APIKey: "anthropic-api-key"}

			model, err := provider.Connect(context.Background(), cfg)
			require.NoError(t, err)
			adapter, ok := model.(*anthropic.Adapter)
			require.True(t, ok, "an anthropic configuration must connect the anthropic adapter, got %T", model)
			_, err = adapter.Cheap().Generate(context.Background(), hello())

			require.NoError(t, err)
			require.Equal(t, []arrival{{Path: "/v1/messages", Header: "anthropic-api-key", Model: "claude-haiku-5-5", Effort: "medium"}}, gateway.arrivals)
		})

		t.Run("with no API key answers the error of the adapter and no model", func(t *testing.T) {
			model, err := provider.Connect(context.Background(), config.Config{Provider: config.ProviderAnthropic, Model: "claude-opus-5-5"})

			require.ErrorContains(t, err, "no API key for the Anthropic API")
			require.Nil(t, model)
		})

		t.Run("a cancel of the context of Generate ends the request at the provider and sends it once", func(t *testing.T) {
			gateway := newHeldGateway(t)
			model, err := provider.Connect(context.Background(), config.Config{Provider: config.ProviderAnthropic, Model: "claude-opus-5-5", Endpoint: gateway.server.URL, APIKey: "anthropic-api-key"})
			require.NoError(t, err)

			err = cancelHeldGenerate(model, gateway)

			require.True(t, errors.Is(err, context.Canceled), "the answer of a cancelled Generate must be context.Canceled, got %v", err)
			require.Equal(t, 1, gateway.arrivalCount())
		})
	})

	t.Run("openai", func(t *testing.T) {
		t.Run("sends the request to the endpoint of the configuration with its key, its model and its effort", func(t *testing.T) {
			gateway := newChatGateway(t, "Hi.", 700, 150)
			cfg := config.Config{
				Provider:     config.ProviderOpenAI,
				Model:        "llama3.1",
				CheapModel:   "llama3.2",
				Effort:       llm.EffortLow,
				Endpoint:     gateway.server.URL + "/v1",
				APIKey:       "openai-api-key",
				APIKeySource: "OPENAI_API_KEY",
			}

			model, err := provider.Connect(context.Background(), cfg)
			require.NoError(t, err)
			answer, err := model.Generate(context.Background(), hello())

			require.NoError(t, err)
			require.Equal(t, llm.Response{Text: "Hi.", Usage: llm.Usage{InputTokens: 700, OutputTokens: 150}}, answer)
			require.Equal(t, []arrival{{Path: "/v1/chat/completions", Header: "Bearer openai-api-key", Model: "llama3.1", Effort: "low"}}, gateway.arrivals)
		})

		t.Run("gives the adapter the cheap model of the configuration", func(t *testing.T) {
			gateway := newChatGateway(t, "Hi.", 10, 5)
			cfg := config.Config{Provider: config.ProviderOpenAI, Model: "llama3.1", CheapModel: "llama3.2", Effort: llm.EffortLow, Endpoint: gateway.server.URL + "/v1"}

			model, err := provider.Connect(context.Background(), cfg)
			require.NoError(t, err)
			adapter, ok := model.(*openai.Adapter)
			require.True(t, ok, "an openai configuration must connect the openai adapter, got %T", model)
			_, err = adapter.Cheap().Generate(context.Background(), hello())

			require.NoError(t, err)
			require.Equal(t, []arrival{{Path: "/v1/chat/completions", Header: "", Model: "llama3.2", Effort: "low"}}, gateway.arrivals)
		})

		t.Run("with no model answers the error of the adapter and no model", func(t *testing.T) {
			model, err := provider.Connect(context.Background(), config.Config{Provider: config.ProviderOpenAI, APIKey: "openai-api-key"})

			require.ErrorContains(t, err, "no model for the OpenAI-compatible API")
			require.Nil(t, model)
		})

		t.Run("a cancel of the context of Generate ends the request at the provider and sends it once", func(t *testing.T) {
			gateway := newHeldGateway(t)
			model, err := provider.Connect(context.Background(), config.Config{Provider: config.ProviderOpenAI, Model: "llama3.1", Endpoint: gateway.server.URL + "/v1"})
			require.NoError(t, err)

			err = cancelHeldGenerate(model, gateway)

			require.True(t, errors.Is(err, context.Canceled), "the answer of a cancelled Generate must be context.Canceled, got %v", err)
			require.Equal(t, 1, gateway.arrivalCount())
		})
	})
}
