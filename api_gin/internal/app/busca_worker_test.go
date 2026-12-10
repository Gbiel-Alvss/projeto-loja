package app

import (
	"context"
	"testing"
	"time"
)

func TestBuscaWorker_NormalizacaoEDrenagemNoShutdown(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	worker := NovoBuscaWorker(env.repo, 10)
	worker.SetFlushInterval(10 * time.Minute) // força dependência da drenagem no Encerrar()
	worker.Iniciar()

	if !worker.RegistrarBusca(EventoBusca{TenantID: defaultTenantID, Termo: "  Teclado MECANICO  ", ResultadosEncontrados: 5, Categoria: " perifericos "}) {
		t.Fatalf("esperava enfileirar evento 1")
	}
	if !worker.RegistrarBusca(EventoBusca{TenantID: defaultTenantID, Termo: "TECLADO mecanico", ResultadosEncontrados: 3, Categoria: "perifericos"}) {
		t.Fatalf("esperava enfileirar evento 2")
	}
	if worker.RegistrarBusca(EventoBusca{TenantID: defaultTenantID, Termo: "   ", ResultadosEncontrados: 0}) {
		t.Fatalf("não esperava aceitar termo vazio após TrimSpace")
	}

	// Encerra o canal e aguarda drenagem via WaitGroup
	worker.Encerrar()

	// Enviar após encerrado não deve causar panic
	if worker.RegistrarBusca(EventoBusca{TenantID: defaultTenantID, Termo: "apos shutdown", ResultadosEncontrados: 1}) {
		t.Fatalf("não esperava enfileirar após encerramento do worker")
	}

	tendencias, err := env.repo.BuscarTendencias(ctx, 7, 10, false)
	if err != nil {
		t.Fatalf("falha ao consultar tendências: %v", err)
	}
	if len(tendencias) != 1 {
		t.Fatalf("esperava 1 termo normalizado agregado, obteve %d: %+v", len(tendencias), tendencias)
	}
	if tendencias[0].Termo != "teclado mecanico" || tendencias[0].TotalBuscas != 2 || tendencias[0].MediaResultados != 4 {
		t.Fatalf("tendência inesperada: %+v", tendencias[0])
	}
}

func TestBuscaWorker_CanalCheioNaoBloqueia(t *testing.T) {
	worker := NovoBuscaWorker(nil, 2)
	// Não iniciamos o consumidor de propósito para encher o buffer

	if !worker.RegistrarBusca(EventoBusca{TenantID: defaultTenantID, Termo: "item 1"}) {
		t.Fatalf("esperava enfileirar item 1")
	}
	if !worker.RegistrarBusca(EventoBusca{TenantID: defaultTenantID, Termo: "item 2"}) {
		t.Fatalf("esperava enfileirar item 2")
	}

	// 3o item deve cair no default imediatamente sem bloquear
	if worker.RegistrarBusca(EventoBusca{TenantID: defaultTenantID, Termo: "item 3"}) {
		t.Fatalf("esperava descarte não-bloqueante com canal cheio")
	}
}

func TestBuscaWorker_ConcorrenciaEDrenagemSemRace(t *testing.T) {
	env := setupTestEnv(t)
	worker := NovoBuscaWorker(env.repo, 5)
	worker.SetTamanhoLote(3)
	worker.SetFlushInterval(20 * time.Millisecond)
	worker.Iniciar()

	done := make(chan struct{})
	for i := 0; i < 4; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				worker.RegistrarBusca(EventoBusca{
					TenantID:              defaultTenantID,
					Termo:                 "  SSD NVMe  ",
					ResultadosEncontrados: 0,
					Categoria:             "armazenamento",
				})
			}
			done <- struct{}{}
		}()
	}

	for i := 0; i < 4; i++ {
		<-done
	}
	worker.Encerrar()

	tendencias, err := env.repo.BuscarTendencias(contextoComTenantID(context.Background(), defaultTenantID), 7, 10, true)
	if err != nil {
		t.Fatalf("erro ao buscar tendências após concorrência: %v", err)
	}
	if len(tendencias) != 1 || tendencias[0].Termo != "ssd nvme" || tendencias[0].TotalBuscas == 0 {
		t.Fatalf("esperava ao menos 1 evento normalizado 'ssd nvme' persistido, obteve %+v", tendencias)
	}
}
