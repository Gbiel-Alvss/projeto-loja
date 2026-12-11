package ia

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"
)

const systemPromptAtendimento = `Você é o assistente de pré-venda da loja.
REGRAS OBRIGATÓRIAS:
1. Use EXCLUSIVAMENTE as informações fornecidas nas seções [PRODUTO], [REGRAS_DA_LOJA] e [RESPOSTAS_ANTERIORES_DA_LOJA].
2. NUNCA invente medidas, voltagem, compatibilidade, prazo de entrega de transportadora/Correios, preço ou política que não esteja explicitamente escrita no contexto.
3. Se a informação perguntada NÃO estiver no contexto, responda de forma curta e honesta orientando o vendedor a confirmar antes de enviar (por exemplo: "Não localizei essa especificação no anúncio — confirme antes de enviar ao comprador.").
4. NUNCA inclua links externos, domínios, telefones, WhatsApp, e-mails, redes sociais ou convites para negociar fora da plataforma.
5. NUNCA mencione faturamento, dados internos ou pedidos de outros clientes.
6. Seja direto, educado e objetivo, respeitando o tom de voz definido em [REGRAS_DA_LOJA].`

func formatarCentavosBRL(centavos int64) string {
	reais := centavos / 100
	resto := centavos % 100
	if resto < 0 {
		resto = -resto
	}
	return fmt.Sprintf("R$ %d,%02d", reais, resto)
}

func montarBlocoProduto(p *ProdutoContexto) string {
	if p == nil {
		return "[PRODUTO]\nNão foi possível carregar automaticamente a ficha técnica deste anúncio."
	}
	var sb strings.Builder
	sb.WriteString("[PRODUTO]\n")
	sb.WriteString(fmt.Sprintf("Canal: %s\n", p.Canal))
	sb.WriteString(fmt.Sprintf("Item ID: %s\n", p.ItemID))
	if p.Titulo != "" {
		sb.WriteString(fmt.Sprintf("Título: %s\n", p.Titulo))
	}
	if p.PrecoCentavos > 0 {
		sb.WriteString(fmt.Sprintf("Preço: %s\n", formatarCentavosBRL(p.PrecoCentavos)))
	}
	sb.WriteString(fmt.Sprintf("Estoque disponível: %d\n", p.Estoque))
	if p.Status != "" {
		sb.WriteString(fmt.Sprintf("Status: %s\n", p.Status))
	}
	if p.Condicao != "" {
		sb.WriteString(fmt.Sprintf("Condição: %s\n", p.Condicao))
	}
	if p.Garantia != "" {
		sb.WriteString(fmt.Sprintf("Garantia do anúncio: %s\n", p.Garantia))
	}
	if len(p.Atributos) > 0 {
		sb.WriteString("Atributos técnicos:\n")
		for _, a := range p.Atributos {
			if strings.TrimSpace(a.Nome) != "" && strings.TrimSpace(a.Valor) != "" {
				sb.WriteString(fmt.Sprintf("- %s: %s\n", a.Nome, a.Valor))
			}
		}
	}
	if len(p.Variacoes) > 0 {
		sb.WriteString("Variações:\n")
		for _, v := range p.Variacoes {
			sb.WriteString(fmt.Sprintf("- %s (estoque: %d", v.Nome, v.Estoque))
			if v.SKU != "" {
				sb.WriteString(", SKU: " + v.SKU)
			}
			sb.WriteString(")\n")
		}
	}
	if strings.TrimSpace(p.Descricao) != "" {
		desc := strings.TrimSpace(p.Descricao)
		if len([]rune(desc)) > 1800 {
			desc = string([]rune(desc)[:1800]) + "..."
		}
		sb.WriteString("Descrição:\n" + desc + "\n")
	}
	return sb.String()
}

func montarBlocoRegras(r *RegrasLoja) string {
	var sb strings.Builder
	sb.WriteString("[REGRAS_DA_LOJA]\n")
	if r == nil {
		sb.WriteString("Tom de voz: " + TomDeVozPadrao + "\n")
		sb.WriteString("(Nenhuma regra adicional cadastrada pela loja.)\n")
		return sb.String()
	}
	if r.PrazoPostagem != "" {
		sb.WriteString("Prazo de postagem: " + r.PrazoPostagem + "\n")
	}
	if r.EmiteNotaFiscal != "" {
		sb.WriteString("Emite Nota Fiscal: " + r.EmiteNotaFiscal + "\n")
	}
	if r.HorarioAtendimento != "" {
		sb.WriteString("Horário de atendimento: " + r.HorarioAtendimento + "\n")
	}
	if r.GarantiaLoja != "" {
		sb.WriteString("Garantia da loja: " + r.GarantiaLoja + "\n")
	}
	if r.RetiradaLocal != "" {
		sb.WriteString("Retirada local: " + r.RetiradaLocal + "\n")
	}
	tom := strings.TrimSpace(r.TomDeVoz)
	if tom == "" {
		tom = TomDeVozPadrao
	}
	sb.WriteString("Tom de voz: " + tom + "\n")
	if r.ObservacoesExtras != "" {
		sb.WriteString("Observações extras: " + r.ObservacoesExtras + "\n")
	}
	return sb.String()
}

func montarBlocoAprendidas(exemplos []RespostaAprendida) string {
	var sb strings.Builder
	sb.WriteString("[RESPOSTAS_ANTERIORES_DA_LOJA]\n")
	if len(exemplos) == 0 {
		sb.WriteString("(Nenhuma resposta anterior similar cadastrada.)\n")
		return sb.String()
	}
	for i, ex := range exemplos {
		sb.WriteString(fmt.Sprintf("%d) Pergunta: %s\n   Resposta aprovada: %s\n", i+1, ex.Pergunta, ex.Resposta))
	}
	return sb.String()
}

// GerarSugestaoAtendimento combina ficha técnica ao vivo, regras da loja, autoaprendizado RAG e guardrail determinístico de compliance (zero tools financeiras).
func (a *AgenteIA) GerarSugestaoAtendimento(
	ctx context.Context,
	tenantID, canal, itemID, pergunta string,
) (ResultadoAtendimento, error) {
	canalNorm := NormalizarCanalAtendimento(canal)
	itemID = strings.TrimSpace(itemID)
	pergunta = strings.TrimSpace(pergunta)

	res := ResultadoAtendimento{
		Canal:     canalNorm,
		ItemID:    itemID,
		Confianca: "media",
	}

	if pergunta == "" {
		return res, errors.New("pergunta é obrigatória")
	}

	// 1. Busca ficha técnica ao vivo do produto (via BuscadorProdutoPort)
	var produto *ProdutoContexto
	if a.BuscadorProduto != nil && itemID != "" {
		p, err := a.BuscadorProduto.BuscarProduto(ctx, tenantID, canalNorm, itemID)
		if err != nil {
			if errors.Is(err, ErrCanalNaoSuportado) {
				res.Aviso = "Busca automática de produto não disponível para este canal; resposta baseada nas regras e histórico da loja."
			} else {
				slog.Warn("falha ao buscar produto no catálogo ao vivo",
					"tenant_id", tenantID,
					"canal", canalNorm,
					"item_id", itemID,
					"err", err,
				)
				res.Aviso = "Não foi possível carregar os dados do anúncio no momento; revise a resposta antes de enviar."
			}
		} else if p != nil {
			produto = p
			res.ProdutoEncontrado = true
			res.Produto = p
		}
	}

	// 2. Carrega regras curtas da loja (via RegrasLojaPort)
	var regras *RegrasLoja
	if a.RegrasLoja != nil {
		if r, err := a.RegrasLoja.ObterRegras(ctx, tenantID); err == nil {
			regras = r
		} else {
			slog.Warn("falha ao carregar regras da loja", "tenant_id", tenantID, "err", err)
		}
	}

	// 3. Busca respostas similares já aprovadas pelo lojista (autoaprendizado pgvector)
	var aprendidas []RespostaAprendida
	if a.Conhecimento != nil {
		if sim, err := a.Conhecimento.BuscarSimilares(ctx, tenantID, canalNorm, itemID, pergunta, 3); err == nil {
			aprendidas = sim
			res.ExemplosUsados = len(sim)
		} else {
			slog.Warn("falha ao buscar respostas aprendidas", "tenant_id", tenantID, "err", err)
		}
	}

	// Define confiança inicial baseada na disponibilidade de contexto
	if produto != nil && len(aprendidas) > 0 {
		res.Confianca = "alta"
	} else if produto != nil || len(aprendidas) > 0 {
		res.Confianca = "media"
	} else {
		res.Confianca = "baixa"
	}

	promptUsuario := fmt.Sprintf("%s\n%s\n%s\n[PERGUNTA_DO_COMPRADOR]\n%s",
		montarBlocoProduto(produto),
		montarBlocoRegras(regras),
		montarBlocoAprendidas(aprendidas),
		pergunta,
	)

	modelo := os.Getenv("GEMINI_MODEL")
	if modelo == "" {
		modelo = "gemini-3.8-flash"
	}

	req := ChatRequest{
		Model: modelo,
		Tools: nil, // Estritamente sem tools financeiras ou administrativas
		Messages: []Message{
			{Role: "system", Content: systemPromptAtendimento},
			{Role: "user", Content: promptUsuario},
		},
	}

	resp, err := a.EnviarChatFn(ctx, req)
	if err != nil || len(resp.Choices) == 0 {
		return res, fmt.Errorf("falha ao gerar sugestão de atendimento: %w", err)
	}

	bruta := strings.TrimSpace(resp.Choices[0].Message.Content)
	comp := SanitizarComplianceMarketplace(canalNorm, bruta)
	res.RespostaSugerida = comp.TextoFinal
	res.ComplianceAjustado = comp.ComplianceAjustado
	res.ComplianceMotivos = comp.Motivos

	if comp.ComplianceAjustado {
		res.Confianca = "baixa"
	}

	return res, nil
}

// RegistrarRespostaAprovadaAsync indexa a resposta aprovada no autoaprendizado em background (timeout 10s), sem nunca bloquear o operador.
func (a *AgenteIA) RegistrarRespostaAprovadaAsync(tenantID, canal, itemID, pergunta, resposta string) {
	if a == nil || a.Conhecimento == nil {
		return
	}
	tenantID = strings.TrimSpace(tenantID)
	canal = NormalizarCanalAtendimento(canal)
	itemID = strings.TrimSpace(itemID)
	pergunta = strings.TrimSpace(pergunta)
	resposta = strings.TrimSpace(resposta)
	if tenantID == "" || pergunta == "" || resposta == "" {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.Conhecimento.SalvarRespostaAprovada(ctx, tenantID, canal, itemID, pergunta, resposta); err != nil {
			slog.Warn("falha assíncrona ao indexar resposta aprovada no autoaprendizado",
				"tenant_id", tenantID,
				"canal", canal,
				"item_id", itemID,
				"err", err,
			)
		}
	}()
}
