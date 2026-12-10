package metrics

import (
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type LojaMetrics struct {
	registry            *prometheus.Registry
	httpDurationSeconds *prometheus.HistogramVec
	httpErrorsTotal     *prometheus.CounterVec
	llmErrorsTotal      *prometheus.CounterVec
	agenteDuration      *prometheus.HistogramVec

	webhooksProcessados atomic.Int64
	webhooksDuplicados  atomic.Int64
	iaRetries           atomic.Int64
	outboxPendentes     atomic.Int64
	outboxFalhas        atomic.Int64

	bufferMu      sync.RWMutex
	bufferBuscaFn func() int
}

var Default = NovaLojaMetrics()

func NovaLojaMetrics() *LojaMetrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	httpDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "loja_http_request_duration_seconds",
			Help:    "Latência das requisições HTTP por rota e status.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "route", "status"},
	)

	httpErrors := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "loja_http_errors_total",
			Help: "Total de erros HTTP 4xx e 5xx por rota.",
		},
		[]string{"method", "route", "status_class", "status"},
	)

	llmErrors := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "loja_llm_api_errors_total",
			Help: "Total de falhas nas chamadas à API da LLM.",
		},
		[]string{"operation", "status"},
	)

	agenteDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "loja_agente_duration_seconds",
			Help:    "Tempo de resposta do agente de IA em segundos.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"mode", "cache", "status"},
	)

	m := &LojaMetrics{
		registry:            reg,
		httpDurationSeconds: httpDuration,
		httpErrorsTotal:     httpErrors,
		llmErrorsTotal:      llmErrors,
		agenteDuration:      agenteDuration,
	}

	reg.MustRegister(
		httpDuration,
		httpErrors,
		llmErrors,
		agenteDuration,
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "loja_webhooks_processados_total",
			Help: "Total de webhooks processados (criados ou atualizados).",
		}, func() float64 { return float64(m.webhooksProcessados.Load()) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "loja_webhooks_duplicados_total",
			Help: "Total de webhooks recebidos como duplicados (idempotentes).",
		}, func() float64 { return float64(m.webhooksDuplicados.Load()) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "loja_ia_retries_total",
			Help: "Total de retries 429/503 realizados na API da IA.",
		}, func() float64 { return float64(m.iaRetries.Load()) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "loja_busca_worker_buffer_len",
			Help: "Quantidade atual de eventos aguardando no buffer do BuscaWorker.",
		}, func() float64 {
			m.bufferMu.RLock()
			fn := m.bufferBuscaFn
			m.bufferMu.RUnlock()
			if fn == nil {
				return 0
			}
			return float64(fn())
		}),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "loja_outbox_pendentes_total",
			Help: "Quantidade atual de eventos pendentes na outbox.",
		}, func() float64 { return float64(m.outboxPendentes.Load()) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "loja_outbox_falhas_total",
			Help: "Quantidade atual de eventos com falha definitiva na outbox.",
		}, func() float64 { return float64(m.outboxFalhas.Load()) }),
	)

	return m
}

func (m *LojaMetrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *LojaMetrics) ObservarHTTP(method, route string, status int, duracao time.Duration) {
	if m == nil {
		return
	}
	statusStr := strconv.Itoa(status)
	m.httpDurationSeconds.WithLabelValues(method, route, statusStr).Observe(duracao.Seconds())

	if status >= 400 && status < 500 {
		m.httpErrorsTotal.WithLabelValues(method, route, "4xx", statusStr).Inc()
	} else if status >= 500 {
		m.httpErrorsTotal.WithLabelValues(method, route, "5xx", statusStr).Inc()
	}
}

func (m *LojaMetrics) ObservarErroLLM(operation, status string) {
	if m == nil {
		return
	}
	m.llmErrorsTotal.WithLabelValues(operation, status).Inc()
}

func (m *LojaMetrics) ObservarAgente(mode, cache, status string, duracao time.Duration) {
	if m == nil {
		return
	}
	m.agenteDuration.WithLabelValues(mode, cache, status).Observe(duracao.Seconds())
}

func (m *LojaMetrics) IncWebhookProcessado() {
	if m != nil {
		m.webhooksProcessados.Add(1)
	}
}

func (m *LojaMetrics) IncWebhookDuplicado() {
	if m != nil {
		m.webhooksDuplicados.Add(1)
	}
}

func (m *LojaMetrics) IncIARetry() {
	if m != nil {
		m.iaRetries.Add(1)
	}
}

func (m *LojaMetrics) AtualizarOutbox(pendentes, falhas int64) {
	if m != nil {
		m.outboxPendentes.Store(pendentes)
		m.outboxFalhas.Store(falhas)
	}
}

func (m *LojaMetrics) RegistrarBufferBuscaFn(fn func() int) {
	if m == nil {
		return
	}
	m.bufferMu.Lock()
	m.bufferBuscaFn = fn
	m.bufferMu.Unlock()
}
