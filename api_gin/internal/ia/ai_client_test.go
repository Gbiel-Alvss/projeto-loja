package ia

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestAIClient_FailFastEm429CotaDiariaSemBackoff(t *testing.T) {
	var chamadas atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chamadas.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"code":429,"message":"Quota exceeded for quota metric GenerateRequestsPerDay"}}`))
	}))
	defer srv.Close()

	inicio := time.Now()
	_, err := ExecutarPostJSONComRetry(
		context.Background(),
		srv.Client(),
		srv.URL,
		nil,
		[]byte(`{}`),
		3,
		2*time.Second, // se houvesse backoff, demoraria >= 2s
	)
	duracao := time.Since(inicio)

	if !errors.Is(err, ErrCotaDiariaExcedida) {
		t.Fatalf("esperava ErrCotaDiariaExcedida, obteve: %v", err)
	}
	if chamadas.Load() != 1 {
		t.Fatalf("esperava exatamente 1 chamada (fail-fast), obteve %d", chamadas.Load())
	}
	if duracao > 500*time.Millisecond {
		t.Fatalf("fail-fast não deveria dormir backoff; levou %v", duracao)
	}
}

func TestAIClient_FallbackModelEm429CotaDiaria(t *testing.T) {
	t.Setenv("LLM_FALLBACK_MODEL", "gemini-2.5-flash-lite")

	var modelos []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ChatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		modelos = append(modelos, req.Model)

		if req.Model != "gemini-2.5-flash-lite" {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"Quota exceeded: PerDay limit reached"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Resposta via fallback"}}]}`))
	}))
	defer srv.Close()

	resp, err := enviarChatComURL(context.Background(), srv.Client(), srv.URL, "k", ChatRequest{
		Model:    "gemini-3.8-flash",
		Messages: []Message{{Role: "user", Content: "oi"}},
	})
	if err != nil {
		t.Fatalf("esperava sucesso via fallback, obteve erro: %v", err)
	}
	if resp.Choices[0].Message.Content != "Resposta via fallback" {
		t.Fatalf("conteúdo inesperado: %q", resp.Choices[0].Message.Content)
	}
	if len(modelos) != 2 || modelos[0] != "gemini-3.8-flash" || modelos[1] != "gemini-2.5-flash-lite" {
		t.Fatalf("sequência de modelos inesperada: %#v", modelos)
	}
}
