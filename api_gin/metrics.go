package main

import (
	"net/http"
	"strconv"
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
}

var appMetrics = NovaLojaMetrics()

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

	reg.MustRegister(httpDuration, httpErrors, llmErrors, agenteDuration)

	return &LojaMetrics{
		registry:            reg,
		httpDurationSeconds: httpDuration,
		httpErrorsTotal:     httpErrors,
		llmErrorsTotal:      llmErrors,
		agenteDuration:      agenteDuration,
	}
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
