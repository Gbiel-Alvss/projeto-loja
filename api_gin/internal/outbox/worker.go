package outbox

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/metrics"
)

const (
	intervaloPadrao     = 5 * time.Second
	lotePadrao          = 20
	maxTentativasPadrao = 5
)

type Worker struct {
	repo          *Repository
	metrics       *metrics.LojaMetrics
	intervalo     time.Duration
	maxTentativas int
	despachar     func(ctx context.Context, evento OutboxEvent) error

	mu       sync.Mutex
	wg       sync.WaitGroup
	cancel   context.CancelFunc
	iniciado bool
}

func NovoWorker(repo *Repository, m *metrics.LojaMetrics) *Worker {
	if m == nil {
		m = metrics.Default
	}
	webhookURL := strings.TrimSpace(os.Getenv("OUTBOX_WEBHOOK_URL"))
	httpClient := &http.Client{Timeout: 10 * time.Second}

	intervalo := intervaloPadrao
	if raw := strings.TrimSpace(os.Getenv("OUTBOX_POLL_INTERVAL")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			intervalo = d
		}
	}

	maxTentativas := maxTentativasPadrao
	if raw := strings.TrimSpace(os.Getenv("OUTBOX_MAX_TENTATIVAS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			maxTentativas = n
		}
	}

	return &Worker{
		repo:          repo,
		metrics:       m,
		intervalo:     intervalo,
		maxTentativas: maxTentativas,
		despachar: func(ctx context.Context, evento OutboxEvent) error {
			if webhookURL != "" {
				_, err := httpx.PostJSONComRetry(
					ctx,
					httpClient,
					webhookURL,
					map[string]string{"X-Event-Type": evento.EventType},
					[]byte(evento.Payload),
					2,
					250*time.Millisecond,
				)
				return err
			}
			slog.Info("evento outbox processado",
				"outbox_id", evento.ID,
				"tenant_id", evento.TenantID,
				"event_type", evento.EventType,
				"aggregate_id", evento.AggregateID,
			)
			return nil
		},
	}
}

func (w *Worker) SetDespachar(fn func(ctx context.Context, evento OutboxEvent) error) {
	if fn != nil {
		w.despachar = fn
	}
}

func (w *Worker) SetMaxTentativas(n int) {
	if n > 0 {
		w.maxTentativas = n
	}
}

func (w *Worker) SetIntervalo(d time.Duration) {
	if d > 0 {
		w.intervalo = d
	}
}

func (w *Worker) atualizarMetricas(ctx context.Context) {
	if w.repo == nil {
		return
	}
	pendentes, falhas, err := w.repo.ContarPorStatus(ctx)
	if err == nil {
		w.metrics.AtualizarOutbox(pendentes, falhas)
	}
}

func (w *Worker) ProcessarLote(ctx context.Context) error {
	eventos, err := w.repo.ListarPendentes(ctx, lotePadrao, w.maxTentativas)
	if err != nil {
		return err
	}

	for _, ev := range eventos {
		if ctx.Err() != nil {
			w.atualizarMetricas(context.Background())
			return ctx.Err()
		}

		if err := w.despachar(ctx, ev); err != nil {
			tentativas := ev.Attempts + 1
			slog.Warn("falha ao processar evento outbox",
				"outbox_id", ev.ID,
				"tenant_id", ev.TenantID,
				"event_type", ev.EventType,
				"attempts", tentativas,
				"err", err,
			)
			_ = w.repo.RegistrarFalha(ctx, ev.ID, tentativas, err.Error(), w.maxTentativas)
			continue
		}

		if err := w.repo.MarcarProcessado(ctx, ev.ID); err != nil {
			slog.Error("erro ao marcar evento outbox como processado", "outbox_id", ev.ID, "err", err)
		}
	}

	w.atualizarMetricas(ctx)
	return nil
}

func (w *Worker) Iniciar(ctx context.Context) {
	w.mu.Lock()
	if w.iniciado {
		w.mu.Unlock()
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	workerCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.iniciado = true
	w.wg.Add(1)
	w.mu.Unlock()

	slog.Info("outbox worker iniciado", "poll_interval", w.intervalo.String(), "max_tentativas", w.maxTentativas)
	ticker := time.NewTicker(w.intervalo)
	go func() {
		defer w.wg.Done()
		defer ticker.Stop()
		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				if err := w.ProcessarLote(workerCtx); err != nil && workerCtx.Err() == nil {
					slog.Error("erro no ciclo do outbox worker", "err", err)
				}
			}
		}
	}()
}

func (w *Worker) Encerrar() {
	w.mu.Lock()
	if !w.iniciado {
		w.mu.Unlock()
		return
	}
	cancel := w.cancel
	w.cancel = nil
	w.iniciado = false
	w.mu.Unlock()

	slog.Info("encerrando outbox worker")
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
	slog.Info("outbox worker encerrado")
}
