package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"
)

const (
	outboxIntervaloPadrao = 5 * time.Second
	outboxLotePadrao      = 20
	outboxMaxTentativas   = 5
)

type OutboxWorker struct {
	repo          *PedidoRepository
	intervalo     time.Duration
	maxTentativas int
	despachar     func(ctx context.Context, evento OutboxEvent) error
}

func NovoOutboxWorker(repo *PedidoRepository) *OutboxWorker {
	webhookURL := os.Getenv("OUTBOX_WEBHOOK_URL")
	httpClient := &http.Client{Timeout: 10 * time.Second}

	return &OutboxWorker{
		repo:          repo,
		intervalo:     outboxIntervaloPadrao,
		maxTentativas: outboxMaxTentativas,
		despachar: func(ctx context.Context, evento OutboxEvent) error {
			if webhookURL != "" {
				_, err := executarPostJSONComRetry(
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
				"event_type", evento.EventType,
				"aggregate_id", evento.AggregateID,
			)
			return nil
		},
	}
}

func (w *OutboxWorker) ProcessarLote(ctx context.Context) error {
	eventos, err := w.repo.ListarOutboxPendentes(ctx, outboxLotePadrao, w.maxTentativas)
	if err != nil {
		return err
	}

	for _, ev := range eventos {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err := w.despachar(ctx, ev); err != nil {
			tentativas := ev.Attempts + 1
			slog.Warn("falha ao processar evento outbox",
				"outbox_id", ev.ID,
				"event_type", ev.EventType,
				"attempts", tentativas,
				"err", err,
			)
			_ = w.repo.RegistrarFalhaOutbox(ctx, ev.ID, tentativas, err.Error(), w.maxTentativas)
			continue
		}

		if err := w.repo.MarcarOutboxProcessado(ctx, ev.ID); err != nil {
			slog.Error("erro ao marcar evento outbox como processado", "outbox_id", ev.ID, "err", err)
		}
	}

	return nil
}

func (w *OutboxWorker) Iniciar(ctx context.Context) {
	ticker := time.NewTicker(w.intervalo)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := w.ProcessarLote(ctx); err != nil && ctx.Err() == nil {
					slog.Error("erro no ciclo do outbox worker", "err", err)
				}
			}
		}
	}()
}
