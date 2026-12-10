package ia

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"unicode"
)

const (
	LimiarSimilaridadePadrao = 0.55
	TopKPoliticasPadrao      = 3
	MaxHistoricoSessao       = 20
)

func tokenizarBuscaLexica(texto string) []string {
	tokens := strings.FieldsFunc(strings.ToLower(texto), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
	})
	var filtrados []string
	for _, tk := range tokens {
		tk = strings.Trim(tk, "-_")
		if len(tk) >= 3 || strings.ContainsAny(tk, "0123456789") {
			filtrados = append(filtrados, tk)
		}
	}
	return filtrados
}

func CalcularScoreLexico(pergunta, texto, secao string) float64 {
	tokensPergunta := tokenizarBuscaLexica(pergunta)
	if len(tokensPergunta) == 0 {
		return 0
	}

	alvo := strings.ToLower(secao + " " + texto)
	tokensAlvo := make(map[string]bool)
	for _, tk := range tokenizarBuscaLexica(alvo) {
		tokensAlvo[tk] = true
	}

	var hits float64
	var pesoTotal float64
	for _, tk := range tokensPergunta {
		peso := 1.0
		if strings.ContainsAny(tk, "0123456789-_") {
			peso = 2.0
		}
		pesoTotal += peso
		if tokensAlvo[tk] || (peso > 1.0 && strings.Contains(alvo, tk)) {
			hits += peso
		}
	}

	if pesoTotal == 0 {
		return 0
	}
	return hits / pesoTotal
}

func SimilaridadeCosseno(v1, v2 []float64) float64 {
	if len(v1) == 0 || len(v1) != len(v2) {
		return 0
	}
	var produto, norm1, norm2 float64
	for i := range v1 {
		produto += v1[i] * v2[i]
		norm1 += v1[i] * v1[i]
		norm2 += v2[i] * v2[i]
	}
	if norm1 == 0 || norm2 == 0 {
		return 0
	}
	return produto / (math.Sqrt(norm1) * math.Sqrt(norm2))
}

func ConsultarPoliticas(
	ctx context.Context,
	pergunta string,
	chunks []ChunkPolitica,
	gerarEmbedding func(context.Context, string) ([]float64, error),
	limiar float64,
	topK int,
) (RespostaPoliticas, error) {
	return ConsultarPoliticasHibrido(ctx, pergunta, chunks, nil, gerarEmbedding, limiar, topK)
}

func ConsultarPoliticasHibrido(
	ctx context.Context,
	pergunta string,
	chunks []ChunkPolitica,
	scoresFTS map[string]float64,
	gerarEmbedding func(context.Context, string) ([]float64, error),
	limiar float64,
	topK int,
) (RespostaPoliticas, error) {
	if strings.TrimSpace(pergunta) == "" {
		return RespostaPoliticas{}, errors.New("pergunta é obrigatória")
	}
	if len(chunks) == 0 {
		return RespostaPoliticas{
			Encontrado: false,
			Mensagem:   "Não há informação cadastrada na base de políticas da loja. Informe ao usuário que não há informação cadastrada e não invente preços, prazos ou políticas.",
		}, nil
	}

	vetorPergunta, err := gerarEmbedding(ctx, pergunta)
	if err != nil {
		return RespostaPoliticas{}, err
	}

	var resultados []ResultadoPolitica
	for _, chunk := range chunks {
		scoreVetorial := SimilaridadeCosseno(vetorPergunta, chunk.Embedding)
		scoreLexico := CalcularScoreLexico(pergunta, chunk.Texto, chunk.Secao)
		if fts, ok := scoresFTS[chunk.ID]; ok && fts > scoreLexico {
			scoreLexico = fts
		}

		notaFinal := scoreVetorial
		if scoreLexico > 0 {
			notaFinal = (0.6 * scoreVetorial) + (0.4 * scoreLexico)
			if scoreLexico >= 0.5 && notaFinal < limiar {
				notaFinal = limiar
			}
		}

		if notaFinal >= limiar {
			resultados = append(resultados, ResultadoPolitica{
				Texto:        chunk.Texto,
				Source:       chunk.Source,
				Secao:        chunk.Secao,
				Categoria:    chunk.Categoria,
				Similaridade: notaFinal,
			})
		}
	}

	if len(resultados) == 0 {
		return RespostaPoliticas{
			Encontrado: false,
			Mensagem:   "Não há informação cadastrada sobre esse tema acima do limiar de similaridade. Informe ao usuário que não há informação cadastrada e não invente preços, prazos ou políticas.",
		}, nil
	}

	sort.Slice(resultados, func(i, j int) bool {
		return resultados[i].Similaridade > resultados[j].Similaridade
	})
	if topK > 0 && len(resultados) > topK {
		resultados = resultados[:topK]
	}

	return RespostaPoliticas{
		Encontrado: true,
		Trechos:    resultados,
	}, nil
}

func SanearHistoricoSessao(registros []MensagemSessao) []Message {
	mensagens := make([]Message, 0, len(registros))
	var usuarioPendente *Message

	for _, r := range registros {
		role := strings.ToLower(strings.TrimSpace(r.Role))
		content := strings.TrimSpace(r.Content)
		if content == "" {
			continue
		}

		switch role {
		case "user":
			msg := Message{Role: "user", Content: content}
			usuarioPendente = &msg
		case "assistant":
			if usuarioPendente == nil {
				continue
			}
			mensagens = append(mensagens, *usuarioPendente, Message{
				Role:    "assistant",
				Content: content,
			})
			usuarioPendente = nil
		}
	}

	return mensagens
}
