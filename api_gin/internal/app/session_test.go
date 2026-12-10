package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPerguntarIAHandler_ComSessionID_LembraHistorico(t *testing.T) {
	env := setupTestEnv(t)

	var mensagensRecebidas [][]Message
	env.agente.EnviarChatFn = func(_ context.Context, req ChatRequest) (ChatResponde, error) {
		copia := make([]Message, len(req.Messages))
		copy(copia, req.Messages)
		mensagensRecebidas = append(mensagensRecebidas, copia)

		if len(mensagensRecebidas) == 1 {
			return ChatResponde{
				Choices: []Choice{{Message: Message{Role: "assistant", Content: "Prazer, Lucas!"}}},
			}, nil
		}
		return ChatResponde{
			Choices: []Choice{{Message: Message{Role: "assistant", Content: "Seu nome é Lucas."}}},
		}, nil
	}

	req1 := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Meu nome é Lucas","session_id":"sessao-1"}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-API-Key", testAPIAuthKey)
	w1 := httptest.NewRecorder()
	env.router.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("esperava 200 na primeira pergunta, obteve %d: %s", w1.Code, w1.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Qual é o meu nome?","session_id":"sessao-1"}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-API-Key", testAPIAuthKey)
	w2 := httptest.NewRecorder()
	env.router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("esperava 200 na segunda pergunta, obteve %d: %s", w2.Code, w2.Body.String())
	}

	if len(mensagensRecebidas) != 2 {
		t.Fatalf("esperava 2 chamadas ao LLM, obteve %d", len(mensagensRecebidas))
	}

	msgs2 := mensagensRecebidas[1]
	if len(msgs2) != 4 {
		t.Fatalf("esperava 4 mensagens na segunda chamada, obteve %d: %+v", len(msgs2), msgs2)
	}
	if msgs2[1].Role != "user" || msgs2[1].Content != "Meu nome é Lucas" {
		t.Fatalf("esperava user1 no histórico, obteve %+v", msgs2[1])
	}
	if msgs2[2].Role != "assistant" || msgs2[2].Content != "Prazer, Lucas!" {
		t.Fatalf("esperava assistant1 no histórico, obteve %+v", msgs2[2])
	}
	if msgs2[3].Role != "user" || msgs2[3].Content != "Qual é o meu nome?" {
		t.Fatalf("esperava user2 por último, obteve %+v", msgs2[3])
	}
}

func TestPerguntarIAHandler_SessoesIsoladas(t *testing.T) {
	env := setupTestEnv(t)

	var ultimaRequisicao ChatRequest
	env.agente.EnviarChatFn = func(_ context.Context, req ChatRequest) (ChatResponde, error) {
		ultimaRequisicao = req
		return ChatResponde{
			Choices: []Choice{{Message: Message{Role: "assistant", Content: "Ok"}}},
		}, nil
	}

	reqA := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Sou a Ana","session_id":"sessao-A"}`))
	reqA.Header.Set("Content-Type", "application/json")
	reqA.Header.Set("X-API-Key", testAPIAuthKey)
	env.router.ServeHTTP(httptest.NewRecorder(), reqA)

	reqB := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Oi","session_id":"sessao-B"}`))
	reqB.Header.Set("Content-Type", "application/json")
	reqB.Header.Set("X-API-Key", testAPIAuthKey)
	env.router.ServeHTTP(httptest.NewRecorder(), reqB)

	if len(ultimaRequisicao.Messages) != 2 {
		t.Fatalf("esperava 2 mensagens em sessao-B isolada, obteve %d: %+v", len(ultimaRequisicao.Messages), ultimaRequisicao.Messages)
	}
}

func TestPerguntarIAHandler_SemSessionID_Stateless(t *testing.T) {
	env := setupTestEnv(t)

	var ultimaRequisicao ChatRequest
	env.agente.EnviarChatFn = func(_ context.Context, req ChatRequest) (ChatResponde, error) {
		ultimaRequisicao = req
		return ChatResponde{
			Choices: []Choice{{Message: Message{Role: "assistant", Content: "Ok"}}},
		}, nil
	}

	for _, body := range []string{`{"pergunta":"Oi 1"}`, `{"pergunta":"Oi 2"}`} {
		req := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", testAPIAuthKey)
		w := httptest.NewRecorder()
		env.router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("esperava 200, obteve %d", w.Code)
		}
	}

	if len(ultimaRequisicao.Messages) != 2 {
		t.Fatalf("esperava modo stateless (2 mensagens), obteve %d", len(ultimaRequisicao.Messages))
	}
}
