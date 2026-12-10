package main

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

const (
	buscaBufferPadrao         = 1000
	buscaLotePadrao           = 50
	buscaFlushIntervaloPadrao = 2 * time.Second
	buscaSaveTimeoutPadrao    = 5 * time.Second
)

type BuscaWorker struct {
	repo          EventoBuscaRepository
	canal         chan EventoBusca
	wg            sync.WaitGroup
	mu            sync.RWMutex
	fechado       bool
	iniciado      bool
	tamanhoLote   int
	flushInterval time.Duration
	saveTimeout   time.Duration
}

func NovoBuscaWorker(repo EventoBuscaRepository, bufferSize int) *BuscaWorker {
	if bufferSize <= 0 {
		bufferSize = buscaBufferPadrao
	}
	return &BuscaWorker{
		repo:          repo,
		canal:         make(chan EventoBusca, bufferSize),
		tamanhoLote:   buscaLotePadrao,
		flushInterval: buscaFlushIntervaloPadrao,
		saveTimeout:   buscaSaveTimeoutPadrao,
	}
}

func (w *BuscaWorker) RegistrarBusca(evento EventoBusca) bool {
	if w == nil {
		return false
	}

	evento.TenantID = strings.TrimSpace(evento.TenantID)
	if evento.TenantID == "" {
		slog.Warn("evento de busca sem tenant_id; evento descartado", "termo", evento.Termo)
		return false
	}

	evento.Termo = strings.ToLower(strings.TrimSpace(evento.Termo))
	evento.Categoria = strings.TrimSpace(evento.Categoria)
	if evento.Termo == "" {
		return false
	}
	if evento.CreatedAt.IsZero() {
		evento.CreatedAt = time.Now().UTC()
	}

	w.mu.RLock()
	defer w.mu.RUnlock()

	if w.fechado {
		slog.Warn("fila de eventos de busca encerrada; evento descartado", "termo", evento.Termo)
		return false
	}

	select {
	case w.canal <- evento:
		return true
	default:
		slog.Warn("fila de eventos de busca cheia; evento descartado",
			"termo", evento.Termo,
			"buffer_cap", cap(w.canal),
		)
		return false
	}
}

func (w *BuscaWorker) Iniciar() {
	if w == nil {
		return
	}

	w.mu.Lock()
	if w.iniciado || w.fechado {
		w.mu.Unlock()
		return
	}
	w.iniciado = true
	w.wg.Add(1)
	w.mu.Unlock()

	slog.Info("worker de eventos de busca iniciado",
		"buffer_cap", cap(w.canal),
		"batch_size", w.tamanhoLote,
	)
	go w.loop()
}

func (w *BuscaWorker) loop() {
	defer w.wg.Done()

	ticker := time.NewTicker(w.flushInterval)
	defer ticker.Stop()

	lote := make([]EventoBusca, 0, w.tamanhoLote)

	for {
		select {
		case ev, ok := <-w.canal:
			if !ok {
				w.flush(lote)
				slog.Info("worker de eventos de busca encerrado após drenar fila")
				return
			}
			lote = append(lote, ev)
			if len(lote) >= w.tamanhoLote {
				w.flush(lote)
				lote = lote[:0]
			}
		case <-ticker.C:
			if len(lote) > 0 {
				w.flush(lote)
				lote = lote[:0]
			}
		}
	}
}

func (w *BuscaWorker) flush(lote []EventoBusca) {
	if len(lote) == 0 || w.repo == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), w.saveTimeout)
	defer cancel()

	// Copia o slice para evitar reutilização concorrente do backing array.
	copia := make([]EventoBusca, len(lote))
	copy(copia, lote)

	if err := w.repo.SalvarEventos(ctx, copia); err != nil {
		slog.Error("erro ao persistir lote de eventos de busca",
			"quantidade", len(copia),
			"err", err,
		)
	}
}

func (w *BuscaWorker) Encerrar() {
	if w == nil {
		return
	}

	w.mu.Lock()
	if w.fechado {
		w.mu.Unlock()
		w.wg.Wait()
		return
	}
	w.fechado = true
	close(w.canal)
	w.mu.Unlock()

	slog.Info("encerrando worker de eventos de busca e drenando fila")
	w.wg.Wait()
}
