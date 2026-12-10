package ia

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"api_gin/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	agente *AgenteIA
}

func NovoHandler(agente *AgenteIA) *Handler {
	return &Handler{agente: agente}
}

type eventoSSE struct {
	Event string
	Data  string
}

// PerguntarIAHandler godoc
// @Summary      Perguntar ao agente de IA
// @Description  Envia pergunta ao agente Gemini (suporta ?stream=true ou Accept: text/event-stream para SSE em tempo real).
// @Tags         ia
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        stream    query     bool               false  "Se true, responde em streaming SSE (text/event-stream)"
// @Param        pergunta  body      PerguntaIARequest  true   "Pergunta e session_id opcional"
// @Success      200       {string}  string
// @Failure      400       {object}  map[string]string
// @Failure      401       {object}  map[string]string
// @Failure      429       {object}  map[string]string
// @Failure      500       {object}  map[string]string
// @Router       /ia/perguntar [post]
func (h *Handler) PerguntarIAHandler(c *gin.Context) {
	var req PerguntaIARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	if utf8.RuneCountInString(req.Pergunta) > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campo 'pergunta' excede o limite de 1000 caracteres"})
		return
	}

	usarStream := c.Query("stream") == "true" || strings.Contains(c.GetHeader("Accept"), "text/event-stream")
	if usarStream {
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Status(http.StatusOK)

		resposta, err := h.agente.ExecutarStream(c.Request.Context(), req.Pergunta, req.SessionID, func(delta string) error {
			c.SSEvent("message", delta)
			c.Writer.Flush()
			return nil
		})
		if err != nil {
			slog.Error("erro ao consultar IA em stream", httpx.ContextoReq(c, "session_id", req.SessionID, "err", err)...)
			c.SSEvent("error", "Falha ao consultar IA")
			c.Writer.Flush()
			return
		}

		c.SSEvent("done", "[DONE]")
		c.Writer.Flush()
		slog.Info("resposta streaming enviada pela IA", httpx.ContextoReq(c, "session_id", req.SessionID, "response_len", len(resposta))...)
		return
	}

	resposta, err := h.agente.Executar(c.Request.Context(), req.Pergunta, req.SessionID)
	if err != nil {
		slog.Error("erro ao consultar IA", httpx.ContextoReq(c, "session_id", req.SessionID, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao consultar IA"})
		return
	}

	slog.Info("resposta recebida da IA", httpx.ContextoReq(c, "session_id", req.SessionID, "response_len", len(resposta))...)
	c.JSON(http.StatusOK, resposta)
}

// PerguntarIAStreamHandler godoc
// @Summary      Perguntar ao agente de IA com streaming SSE
// @Description  Responde em tempo real via Server-Sent Events (event: status, delta, done, error). Usa authRBACMiddleware e rateLimitMiddleware isolados por tenant.
// @Tags         ia
// @Accept       json
// @Produce      text/event-stream
// @Security     ApiKeyAuth
// @Param        pergunta  body      PerguntaIARequest  true  "Pergunta e session_id opcional"
// @Success      200       {string}  string
// @Failure      400       {object}  map[string]string
// @Failure      401       {object}  map[string]string
// @Failure      429       {object}  map[string]string
// @Router       /ia/perguntar/stream [post]
func (h *Handler) PerguntarIAStreamHandler(c *gin.Context) {
	var req PerguntaIARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	if utf8.RuneCountInString(req.Pergunta) > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campo 'pergunta' excede o limite de 1000 caracteres"})
		return
	}

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()

	eventos := make(chan eventoSSE, 16)
	concluido := make(chan struct{})
	go func() {
		defer close(concluido)
		defer close(eventos)
		emit := func(event, payload string) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case eventos <- eventoSSE{Event: event, Data: payload}:
				return nil
			}
		}

		if err := h.agente.PerguntarStream(ctx, req.SessionID, req.Pergunta, emit); err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("erro ao consultar IA em stream dedicado", httpx.ContextoReq(c, "session_id", req.SessionID, "err", err)...)
			_ = emit("error", MarshalEventoSSE(map[string]string{"erro": "Falha ao consultar IA"}))
		}
	}()

	c.Writer.WriteHeaderNow()
	for {
		select {
		case <-ctx.Done():
			<-concluido
			return
		case ev, ok := <-eventos:
			if !ok {
				<-concluido
				return
			}
			_, _ = io.WriteString(c.Writer, "event: "+ev.Event+"\ndata: "+ev.Data+"\n\n")
			c.Writer.Flush()
		}
	}
}
