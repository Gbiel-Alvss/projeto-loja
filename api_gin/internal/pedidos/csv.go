package pedidos

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"api_gin/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

const MaxCSVUploadBytes int64 = 5 << 20 // 5 MB

func NormalizarCanalCSV(canal string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(canal)) {
	case "mercado_livre", "shopee", "outro":
		return strings.ToLower(strings.TrimSpace(canal)), true
	default:
		return "", false
	}
}

func NormalizarStatusCSV(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "pago", "paid", "confirmado", "concluido", "concluído", "entregue", "completed":
		return "CONFIRMADO"
	case "pendente", "pendente_confirmacao", "pending", "aguardando":
		return StatusPedidoSDK
	case "cancelado", "cancelled", "canceled", "estornado", "refunded":
		return "CANCELADO"
	default:
		return "CONFIRMADO"
	}
}

func DetectarSeparadorCSV(conteudo []byte) rune {
	semBOM := bytes.TrimPrefix(conteudo, []byte{0xEF, 0xBB, 0xBF})
	primeiraLinha := string(semBOM)
	if idx := strings.IndexAny(primeiraLinha, "\r\n"); idx >= 0 {
		primeiraLinha = primeiraLinha[:idx]
	}
	if strings.Count(primeiraLinha, ";") > strings.Count(primeiraLinha, ",") {
		return ';'
	}
	return ','
}

func normalizarCabecalhoCSV(h string) string {
	h = strings.TrimPrefix(h, "\uFEFF")
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.ReplaceAll(h, " ", "_")
	return h
}

func ParseLinhasCSV(conteudo []byte) ([]LinhaPedidoCSV, []ImportarCSVErroItem, error) {
	semBOM := bytes.TrimPrefix(conteudo, []byte{0xEF, 0xBB, 0xBF})
	sep := DetectarSeparadorCSV(semBOM)

	reader := csv.NewReader(bytes.NewReader(semBOM))
	reader.Comma = sep
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		return nil, nil, errors.New("arquivo CSV vazio ou inválido")
	}

	colIdx := map[string]int{}
	for idx, col := range header {
		norm := normalizarCabecalhoCSV(col)
		switch norm {
		case "external_id", "id_pedido", "order_id", "numero_pedido", "número_pedido", "id":
			if _, ok := colIdx["external_id"]; !ok {
				colIdx["external_id"] = idx
			}
		case "cliente", "comprador", "nome_cliente", "customer":
			if _, ok := colIdx["cliente"]; !ok {
				colIdx["cliente"] = idx
			}
		case "produto", "item", "titulo", "título", "nome_produto", "descricao", "descrição":
			if _, ok := colIdx["produto"]; !ok {
				colIdx["produto"] = idx
			}
		case "quantidade", "qtd", "qty":
			if _, ok := colIdx["quantidade"]; !ok {
				colIdx["quantidade"] = idx
			}
		case "valor", "valor_total", "total", "preco", "preço":
			if _, ok := colIdx["valor"]; !ok {
				colIdx["valor"] = idx
			}
		case "status", "situacao", "situação":
			if _, ok := colIdx["status"]; !ok {
				colIdx["status"] = idx
			}
		}
	}

	if _, ok := colIdx["external_id"]; !ok {
		return nil, nil, errors.New("cabeçalho obrigatório 'external_id' (ou id_pedido/order_id/numero_pedido) não encontrado")
	}
	if _, ok := colIdx["valor"]; !ok {
		return nil, nil, errors.New("cabeçalho obrigatório 'valor' (ou valor_total/total/preco) não encontrado")
	}

	lerCampo := func(record []string, nome string) string {
		idx, ok := colIdx[nome]
		if !ok || idx < 0 || idx >= len(record) {
			return ""
		}
		return strings.TrimSpace(record[idx])
	}

	var validas []LinhaPedidoCSV
	erros := make([]ImportarCSVErroItem, 0)
	numLinha := 1

	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		numLinha++
		if err != nil {
			erros = append(erros, ImportarCSVErroItem{Linha: numLinha, Motivo: "erro ao ler linha CSV"})
			continue
		}

		vazia := true
		for _, campo := range record {
			if strings.TrimSpace(campo) != "" {
				vazia = false
				break
			}
		}
		if vazia {
			continue
		}

		extID := lerCampo(record, "external_id")
		if extID == "" {
			erros = append(erros, ImportarCSVErroItem{Linha: numLinha, Motivo: "external_id ausente"})
			continue
		}

		valorRaw := lerCampo(record, "valor")
		valorCentavos, errValor := ParseValorParaCentavos(valorRaw)
		if errValor != nil {
			erros = append(erros, ImportarCSVErroItem{Linha: numLinha, Motivo: fmt.Sprintf("valor inválido: %q", valorRaw)})
			continue
		}

		qtd := 1
		if qtdRaw := lerCampo(record, "quantidade"); qtdRaw != "" {
			parsedQtd, errQtd := strconv.Atoi(qtdRaw)
			if errQtd != nil || parsedQtd < 1 {
				erros = append(erros, ImportarCSVErroItem{Linha: numLinha, Motivo: fmt.Sprintf("quantidade inválida: %q", qtdRaw)})
				continue
			}
			qtd = parsedQtd
		}

		cliente := lerCampo(record, "cliente")
		if cliente == "" {
			cliente = "Cliente Marketplace"
		}
		produto := lerCampo(record, "produto")
		if produto == "" {
			produto = "Pedido " + extID
		}

		validas = append(validas, LinhaPedidoCSV{
			Linha:         numLinha,
			ExternalID:    extID,
			Cliente:       cliente,
			Produto:       produto,
			Quantidade:    qtd,
			ValorCentavos: valorCentavos,
			Status:        NormalizarStatusCSV(lerCampo(record, "status")),
		})
	}

	return validas, erros, nil
}

// ImportarPedidosCSVHandler godoc
// @Summary      Importar pedidos via CSV (Mercado Livre / Shopee / Outro)
// @Description  Faz upload de planilha CSV (máx 5 MB, separador ',' ou ';'), converte valores para int64 centavos e importa de forma idempotente por (tenant_id, external_id). Requer perfil admin ou financeiro.
// @Tags         pedidos
// @Accept       multipart/form-data
// @Produce      json
// @Security     ApiKeyAuth
// @Param        canal    formData  string  true  "Canal de origem (mercado_livre, shopee, outro)"
// @Param        arquivo  formData  file    true  "Arquivo CSV de pedidos"
// @Success      200      {object}  ImportarCSVResponse
// @Failure      400      {object}  map[string]string
// @Failure      401      {object}  map[string]string
// @Failure      403      {object}  map[string]string
// @Failure      413      {object}  map[string]string
// @Router       /pedidos/importar-csv [post]
func (h *Handler) ImportarPedidosCSVHandler(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxCSVUploadBytes)
	if err := c.Request.ParseMultipartForm(MaxCSVUploadBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Arquivo CSV excede o limite de 5 MB"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "Formulário multipart inválido"})
		return
	}

	canal, ok := NormalizarCanalCSV(c.PostForm("canal"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Canal inválido; use mercado_livre, shopee ou outro"})
		return
	}

	fileHeader, err := c.FormFile("arquivo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campo 'arquivo' (.csv) é obrigatório"})
		return
	}
	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Não foi possível abrir o arquivo enviado"})
		return
	}
	defer f.Close()

	conteudo, err := io.ReadAll(io.LimitReader(f, MaxCSVUploadBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Falha ao ler arquivo CSV"})
		return
	}
	if int64(len(conteudo)) > MaxCSVUploadBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Arquivo CSV excede o limite de 5 MB"})
		return
	}

	linhas, errosParse, err := ParseLinhasCSV(conteudo)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	importados, duplicados, err := h.service.ImportarPedidosCSV(c.Request.Context(), canal, linhas)
	if err != nil {
		slog.Error("erro ao importar pedidos CSV", httpx.ContextoReq(c, "canal", canal, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao importar CSV"})
		return
	}

	c.JSON(http.StatusOK, ImportarCSVResponse{
		Importados: importados,
		Duplicados: duplicados,
		Erros:      errosParse,
	})
}
