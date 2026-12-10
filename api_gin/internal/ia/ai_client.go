package ia

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"api_gin/internal/platform/metrics"
)

const (
	maxTentativasHTTP = 3
	backoffBaseHTTP   = 500 * time.Millisecond
)

var ErrCotaDiariaExcedida = errors.New("cota diária da API da LLM excedida")

// IsDailyQuotaExceeded identifica respostas 429 de esgotamento de cota diária (fail-fast sem backoff).
func IsDailyQuotaExceeded(statusCode int, body []byte) bool {
	if statusCode != http.StatusTooManyRequests {
		return false
	}
	texto := string(body)
	return strings.Contains(texto, "GenerateRequestsPerDay") || strings.Contains(texto, "PerDay")
}

func ExecutarPostJSONComRetry(
	ctx context.Context,
	client *http.Client,
	url string,
	headers map[string]string,
	body []byte,
	maxTentativas int,
	esperaBase time.Duration,
) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if maxTentativas <= 0 {
		maxTentativas = 1
	}

	var ultimoErro error
	for tentativa := 0; tentativa < maxTentativas; tentativa++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(body))
		if err != nil {
			return nil, err
		}
		for k, v := range headers {
			httpReq.Header.Set(k, v)
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(httpReq)
		if err != nil {
			if ctx.Err() != nil {
				metrics.Default.ObservarErroLLM("http", "canceled")
				return nil, ctx.Err()
			}
			metrics.Default.ObservarErroLLM("http", "network")
			ultimoErro = err
		} else {
			corpoBytes, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				if ctx.Err() != nil {
					metrics.Default.ObservarErroLLM("http", "canceled")
					return nil, ctx.Err()
				}
				metrics.Default.ObservarErroLLM("http", "read_error")
				ultimoErro = readErr
			} else if resp.StatusCode == http.StatusOK {
				return corpoBytes, nil
			} else {
				metrics.Default.ObservarErroLLM("http", strconv.Itoa(resp.StatusCode))
				if IsDailyQuotaExceeded(resp.StatusCode, corpoBytes) {
					return nil, fmt.Errorf("%w: status %d da Google: %s", ErrCotaDiariaExcedida, resp.StatusCode, string(corpoBytes))
				}
				ultimoErro = fmt.Errorf("status %d da Google: %s", resp.StatusCode, string(corpoBytes))
				if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable {
					return nil, ultimoErro
				}
			}
		}

		if tentativa < maxTentativas-1 && esperaBase > 0 {
			metrics.Default.IncIARetry()
			timer := time.NewTimer(esperaBase * time.Duration(1<<tentativa))
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	}

	return nil, ultimoErro
}

func enviarChatComURL(ctx context.Context, client *http.Client, endpoint, apiKey string, req ChatRequest) (ChatResponde, error) {
	tentar := func(r ChatRequest) (ChatResponde, error) {
		dadosJSON, err := json.Marshal(r)
		if err != nil {
			return ChatResponde{}, err
		}

		corpoBytes, err := ExecutarPostJSONComRetry(
			ctx,
			client,
			endpoint,
			map[string]string{"Authorization": "Bearer " + apiKey},
			dadosJSON,
			maxTentativasHTTP,
			backoffBaseHTTP,
		)
		if err != nil {
			return ChatResponde{}, err
		}

		var chatResp ChatResponde
		if err := json.Unmarshal(corpoBytes, &chatResp); err != nil {
			return ChatResponde{}, err
		}

		if len(chatResp.Choices) == 0 {
			return ChatResponde{}, errors.New("Resposta da IA veio vazia")
		}
		return chatResp, nil
	}

	resp, err := tentar(req)
	if err != nil && errors.Is(err, ErrCotaDiariaExcedida) {
		if fallback := strings.TrimSpace(os.Getenv("LLM_FALLBACK_MODEL")); fallback != "" && fallback != req.Model {
			reqFallback := req
			reqFallback.Model = fallback
			return tentar(reqFallback)
		}
	}
	return resp, err
}

func EnviarChat(ctx context.Context, req ChatRequest) (ChatResponde, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return ChatResponde{}, errors.New("Chave API não configurada")
	}

	client := &http.Client{Timeout: 60 * time.Second}
	return enviarChatComURL(
		ctx,
		client,
		"https://generativelanguage.googleapis.com/v1beta/openai/chat/completions",
		apiKey,
		req,
	)
}

func GerarEmbedding(ctx context.Context, texto string) ([]float64, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return nil, errors.New("Chave API não configurada")
	}

	payload := map[string]any{
		"model": "models/gemini-embedding-001",
		"content": map[string]any{
			"parts": []map[string]string{{"text": texto}},
		},
	}

	dadosJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	client := &http.Client{Timeout: 30 * time.Second}
	corpoBytes, err := ExecutarPostJSONComRetry(
		ctx,
		client,
		"https://generativelanguage.googleapis.com/v1beta/models/gemini-embedding-001:embedContent",
		map[string]string{"x-goog-api-key": apiKey},
		dadosJSON,
		maxTentativasHTTP,
		backoffBaseHTTP,
	)
	if err != nil {
		return nil, err
	}

	var embResp struct {
		Embedding struct {
			Values []float64 `json:"values"`
		} `json:"embedding"`
	}
	if err := json.Unmarshal(corpoBytes, &embResp); err != nil {
		return nil, err
	}
	if len(embResp.Embedding.Values) == 0 {
		return nil, errors.New("embedding retornado pela API veio vazio")
	}
	return embResp.Embedding.Values, nil
}

func ExecutarChatStreamComCliente(
	ctx context.Context,
	client *http.Client,
	url string,
	apiKey string,
	req ChatRequest,
	onDelta func(string) error,
) (Message, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	tentarStream := func(r ChatRequest) (Message, error) {
		r.Stream = true
		dadosJSON, err := json.Marshal(r)
		if err != nil {
			return Message{}, err
		}

		var ultimoErro error
		for tentativa := 0; tentativa < maxTentativasHTTP; tentativa++ {
			if err := ctx.Err(); err != nil {
				return Message{}, err
			}

			httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(dadosJSON))
			if err != nil {
				return Message{}, err
			}
			httpReq.Header.Set("Authorization", "Bearer "+apiKey)
			httpReq.Header.Set("Content-Type", "application/json")
			httpReq.Header.Set("Accept", "text/event-stream")

			resp, err := client.Do(httpReq)
			if err != nil {
				if ctx.Err() != nil {
					metrics.Default.ObservarErroLLM("chat_stream", "canceled")
					return Message{}, ctx.Err()
				}
				metrics.Default.ObservarErroLLM("chat_stream", "network")
				ultimoErro = err
			} else if resp.StatusCode == http.StatusOK {
				defer resp.Body.Close()
				return LerStreamSSEChat(ctx, resp.Body, onDelta)
			} else {
				metrics.Default.ObservarErroLLM("chat_stream", strconv.Itoa(resp.StatusCode))
				corpoErro, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if IsDailyQuotaExceeded(resp.StatusCode, corpoErro) {
					return Message{}, fmt.Errorf("%w: status %d da Google: %s", ErrCotaDiariaExcedida, resp.StatusCode, string(corpoErro))
				}
				ultimoErro = fmt.Errorf("status %d da Google: %s", resp.StatusCode, string(corpoErro))
				if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable {
					return Message{}, ultimoErro
				}
			}

			if tentativa < maxTentativasHTTP-1 {
				metrics.Default.IncIARetry()
				timer := time.NewTimer(backoffBaseHTTP * time.Duration(1<<tentativa))
				select {
				case <-ctx.Done():
					timer.Stop()
					return Message{}, ctx.Err()
				case <-timer.C:
				}
			}
		}

		return Message{}, ultimoErro
	}

	msg, err := tentarStream(req)
	if err != nil && errors.Is(err, ErrCotaDiariaExcedida) {
		if fallback := strings.TrimSpace(os.Getenv("LLM_FALLBACK_MODEL")); fallback != "" && fallback != req.Model {
			reqFallback := req
			reqFallback.Model = fallback
			return tentarStream(reqFallback)
		}
	}
	return msg, err
}

func mergeExtraContent(atual, novo any) any {
	if novo == nil {
		return atual
	}
	mapaNovo, okNovo := novo.(map[string]any)
	if okNovo && len(mapaNovo) == 0 {
		return atual
	}
	if atual == nil {
		return novo
	}
	mapaAtual, okAtual := atual.(map[string]any)
	if okAtual && okNovo {
		mesclado := make(map[string]any, len(mapaAtual)+len(mapaNovo))
		for k, v := range mapaAtual {
			mesclado[k] = v
		}
		for k, v := range mapaNovo {
			if v == nil {
				continue
			}
			if subAtual, existe := mesclado[k]; existe {
				mesclado[k] = mergeExtraContent(subAtual, v)
			} else {
				mesclado[k] = v
			}
		}
		return mesclado
	}
	return novo
}

func LerStreamSSEChat(ctx context.Context, r io.Reader, onDelta func(string) error) (Message, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var conteudo strings.Builder
	var extraContent any
	toolCallsPorIndice := make(map[int]*ToolCall)
	indicePorID := make(map[string]int)
	var ordemIndices []int
	proximoIndice := 0

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return Message{}, err
		}
		linha := strings.TrimSpace(scanner.Text())
		if linha == "" || strings.HasPrefix(linha, ":") {
			continue
		}
		if !strings.HasPrefix(linha, "data:") {
			continue
		}

		payload := strings.TrimSpace(strings.TrimPrefix(linha, "data:"))
		if payload == "[DONE]" {
			break
		}

		var chunk struct {
			Choices []struct {
				Delta struct {
					Content      string `json:"content"`
					ExtraContent any    `json:"extra_content,omitempty"`
					ToolCalls    []struct {
						Index        *int   `json:"index"`
						ID           string `json:"id"`
						Type         string `json:"type"`
						ExtraContent any    `json:"extra_content,omitempty"`
						Function     struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}

		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) == 0 {
			continue
		}

		delta := chunk.Choices[0].Delta
		if delta.ExtraContent != nil {
			extraContent = mergeExtraContent(extraContent, delta.ExtraContent)
		}
		if delta.Content != "" {
			conteudo.WriteString(delta.Content)
			if onDelta != nil {
				if err := onDelta(delta.Content); err != nil {
					return Message{}, err
				}
			}
		}

		for pos, tc := range delta.ToolCalls {
			idx := pos
			if tc.Index != nil {
				idx = *tc.Index
			} else if tc.ID != "" {
				if existente, ok := indicePorID[tc.ID]; ok {
					idx = existente
				} else {
					idx = proximoIndice
				}
			}

			atual, existe := toolCallsPorIndice[idx]
			if !existe {
				atual = &ToolCall{Type: "function"}
				toolCallsPorIndice[idx] = atual
				ordemIndices = append(ordemIndices, idx)
				if idx >= proximoIndice {
					proximoIndice = idx + 1
				}
			}
			if tc.ID != "" {
				atual.ID = tc.ID
				indicePorID[tc.ID] = idx
			}
			if tc.Type != "" {
				atual.Type = tc.Type
			}
			if tc.ExtraContent != nil {
				atual.ExtraContent = mergeExtraContent(atual.ExtraContent, tc.ExtraContent)
			}
			if tc.Function.Name != "" {
				atual.Function.Name += tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				atual.Function.Arguments += tc.Function.Arguments
			}
		}
	}

	if err := ctx.Err(); err != nil {
		return Message{}, err
	}
	if err := scanner.Err(); err != nil {
		return Message{}, err
	}

	var calls []ToolCall
	for i, idx := range ordemIndices {
		tc := *toolCallsPorIndice[idx]
		if strings.TrimSpace(tc.Type) == "" {
			tc.Type = "function"
		}
		if strings.TrimSpace(tc.ID) == "" {
			tc.ID = fmt.Sprintf("call_%d", i+1)
		}
		if strings.TrimSpace(tc.Function.Arguments) == "" {
			tc.Function.Arguments = "{}"
		}
		calls = append(calls, tc)
	}

	return Message{
		Role:        "assistant",
		Content:     conteudo.String(),
		ToolCalls:   calls,
		ExtraConent: extraContent,
	}, nil
}

func EnviarChatStream(ctx context.Context, req ChatRequest, onDelta func(string) error) (Message, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return Message{}, errors.New("Chave API não configurada")
	}

	client := &http.Client{Timeout: 60 * time.Second}
	return ExecutarChatStreamComCliente(
		ctx,
		client,
		"https://generativelanguage.googleapis.com/v1beta/openai/chat/completions",
		apiKey,
		req,
		onDelta,
	)
}
