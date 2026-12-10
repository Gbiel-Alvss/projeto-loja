package app

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestService_ProcessarPedido_CalculoFreteEStatus(t *testing.T) {
	env := setupTestEnv(t)

	recibo, err := env.service.ProcessarPedido(contextoComTenantID(context.Background(), defaultTenantID), Pedido{
		Cliente: "Fernanda",
		Status:  "CANCELADO", // deve ser sobrescrito para CONFIRMADO na criação
		Itens: []Item{
			{Nome: "Teclado", Preco: 25050},
			{Nome: "Mousepad", Preco: 4950},
		},
	})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if recibo.ID <= 0 {
		t.Fatalf("esperava pedido_id > 0, obteve %d", recibo.ID)
	}
	if recibo.Status != "CONFIRMADO" {
		t.Fatalf("esperava status CONFIRMADO, obteve %q", recibo.Status)
	}
	if recibo.TotalItems != 30000 {
		t.Fatalf("esperava total_items 30000 centavos, obteve %d", recibo.TotalItems)
	}
	if recibo.Frete != 1500 {
		t.Fatalf("esperava frete 1500 centavos, obteve %d", recibo.Frete)
	}
	if recibo.TotalFinal != 31500 {
		t.Fatalf("esperava total_final 31500 centavos, obteve %d", recibo.TotalFinal)
	}
}

func TestService_ObterFaturamento_BancoVazioEMultiplosPedidos(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	vazio := env.service.ObterFaturamento(ctx)
	if vazio.TotalPedidos != 0 || vazio.TotalFaturado != 0 {
		t.Fatalf("esperava faturamento zerado, obteve %+v", vazio)
	}

	p1 := criarPedidoTeste(t, env.service, "Alice", []Item{{Nome: "Monitor", Preco: 90000}})
	p2 := criarPedidoTeste(t, env.service, "Bruno", []Item{{Nome: "Cabo", Preco: 3500}, {Nome: "Fonte", Preco: 6500}})
	p3 := criarPedidoTeste(t, env.service, "Caio", []Item{{Nome: "Headset", Preco: 20000}})

	if _, err := env.service.AtualizarStatusPedido(ctx, p2.ID, "ENVIADO"); err != nil {
		t.Fatalf("falha ao atualizar status de p2: %v", err)
	}
	if _, err := env.service.AtualizarStatusPedido(ctx, p3.ID, "CANCELADO"); err != nil {
		t.Fatalf("falha ao cancelar p3: %v", err)
	}

	fat := env.service.ObterFaturamento(ctx)
	if fat.TotalPedidos != 2 {
		t.Fatalf("esperava 2 pedidos ativos (p1=%d, p2=%d), obteve %d", p1.ID, p2.ID, fat.TotalPedidos)
	}
	if fat.TotalFaturado != 103000 {
		t.Fatalf("esperava total_faturado 103000 centavos, obteve %d", fat.TotalFaturado)
	}
}

func TestService_AtualizarStatusPedido_NormalizacaoEValidacao(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)
	criado := criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Webcam", Preco: 18000}})

	for _, entrada := range []string{" em_preparacao ", "ENVIADO", "entregue", "CONFIRMADO", "cancelado"} {
		atualizado, err := env.service.AtualizarStatusPedido(ctx, criado.ID, entrada)
		if err != nil {
			t.Fatalf("erro inesperado para status %q: %v", entrada, err)
		}
		if atualizado.Status == "" {
			t.Fatalf("status retornado veio vazio para %q", entrada)
		}
	}

	if _, err := env.service.AtualizarStatusPedido(ctx, criado.ID, "EXTRAVIADO"); !errors.Is(err, ErrStatusInvalido) {
		t.Fatalf("esperava ErrStatusInvalido, obteve %v", err)
	}

	if _, err := env.service.AtualizarStatusPedido(ctx, 9999, "ENVIADO"); !errors.Is(err, ErrPedidoNaoEncontrado) {
		t.Fatalf("esperava ErrPedidoNaoEncontrado, obteve %v", err)
	}
}

func TestService_RemoverPedido(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)
	criado := criarPedidoTeste(t, env.service, "Mariana", []Item{{Nome: "SSD", Preco: 40000}})

	if err := env.service.RemoverPedido(ctx, criado.ID); err != nil {
		t.Fatalf("erro inesperado ao remover pedido: %v", err)
	}

	if _, err := env.service.BuscarPedidoPorID(ctx, criado.ID); !errors.Is(err, ErrPedidoNaoEncontrado) {
		t.Fatalf("esperava ErrPedidoNaoEncontrado após remoção, obteve %v", err)
	}

	if err := env.service.RemoverPedido(ctx, criado.ID); !errors.Is(err, ErrPedidoNaoEncontrado) {
		t.Fatalf("esperava ErrPedidoNaoEncontrado na segunda remoção, obteve %v", err)
	}
}

func TestService_SimilaridadeCosseno_CasosBorda(t *testing.T) {
	if s := SimilaridadeCosseno([]float64{1, 0}, []float64{1, 0}); math.Abs(s-1.0) > 1e-9 {
		t.Fatalf("esperava 1.0 para vetores idênticos, obteve %f", s)
	}
	if s := SimilaridadeCosseno([]float64{1, 0}, []float64{0, 1}); s != 0 {
		t.Fatalf("esperava 0 para vetores ortogonais, obteve %f", s)
	}
	if s := SimilaridadeCosseno([]float64{1, 2}, []float64{1}); s != 0 {
		t.Fatalf("esperava 0 para tamanhos diferentes, obteve %f", s)
	}
	if s := SimilaridadeCosseno([]float64{0, 0}, []float64{1, 2}); s != 0 {
		t.Fatalf("esperava 0 para vetor nulo, obteve %f", s)
	}
	if s := SimilaridadeCosseno(nil, nil); s != 0 {
		t.Fatalf("esperava 0 para slices vazios, obteve %f", s)
	}
}

func TestService_ProcessarPedido_IdempotenciaExternalID(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	extID := "wh-pedido-101"
	pedido := Pedido{
		ExternalID: &extID,
		Cliente:    "Lucas",
		Itens:      []Item{{Nome: "Teclado", Preco: 35000}},
	}

	r1, err := env.service.ProcessarPedido(ctx, pedido)
	if err != nil {
		t.Fatalf("erro na 1a chamada: %v", err)
	}
	r2, err := env.service.ProcessarPedido(ctx, pedido)
	if err != nil {
		t.Fatalf("erro na 2a chamada idempotente: %v", err)
	}

	if r1.ID != r2.ID || r1.TotalFinal != r2.TotalFinal {
		t.Fatalf("esperava mesmo recibo nas duas chamadas: r1=%+v r2=%+v", r1, r2)
	}

	pedidos := env.service.ListarPedidos(ctx)
	if len(pedidos) != 1 {
		t.Fatalf("esperava exatamente 1 pedido salvo, obteve %d", len(pedidos))
	}
}

func TestService_OutboxTransacional_CriaAtualizaRemove(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	recibo := criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})
	if _, err := env.service.AtualizarStatusPedido(ctx, recibo.ID, "ENVIADO"); err != nil {
		t.Fatalf("erro ao atualizar status: %v", err)
	}
	if err := env.service.RemoverPedido(ctx, recibo.ID); err != nil {
		t.Fatalf("erro ao remover pedido: %v", err)
	}

	eventos, err := env.repo.ListarOutboxPendentes(ctx, 10, outboxMaxTentativas)
	if err != nil {
		t.Fatalf("erro ao listar outbox: %v", err)
	}
	if len(eventos) != 3 {
		t.Fatalf("esperava 3 eventos na outbox, obteve %d", len(eventos))
	}

	esperados := []string{"pedido.criado", "pedido.status_atualizado", "pedido.removido"}
	for i, tipo := range esperados {
		if eventos[i].EventType != tipo || eventos[i].AggregateID != recibo.ID || eventos[i].Status != "PENDING" {
			t.Fatalf("evento[%d] inesperado: %+v", i, eventos[i])
		}
	}
}

func TestService_OutboxTransacional_RollbackEmFalha(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	// Simula falha na gravação da outbox removendo a tabela outbox_events
	if err := env.db.Migrator().DropTable(&OutboxEvent{}); err != nil {
		t.Fatalf("erro ao remover tabela outbox_events: %v", err)
	}

	_, err := env.service.ProcessarPedido(ctx, Pedido{
		Cliente: "Rollback",
		Itens:   []Item{{Nome: "Mouse", Preco: 10000}},
	})
	if err == nil {
		t.Fatalf("esperava erro quando gravação na outbox falha")
	}

	// Pedido e itens devem ter sofrido rollback completo
	if pedidos := env.service.ListarPedidos(ctx); len(pedidos) != 0 {
		t.Fatalf("esperava 0 pedidos após rollback transacional, obteve %d", len(pedidos))
	}
	var totalItens int64
	env.db.Model(&Item{}).Count(&totalItens)
	if totalItens != 0 {
		t.Fatalf("esperava 0 itens após rollback transacional, obteve %d", totalItens)
	}
}

func TestOutboxWorker_ProcessaEFalha(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()

	criarPedidoTeste(t, env.service, "Ana", []Item{{Nome: "Monitor", Preco: 90000}})

	worker := NovoOutboxWorker(env.repo)
	worker.SetMaxTentativas(2)

	// 1a tentativa falha -> permanece PENDING com attempts=1
	worker.SetDespachar(func(context.Context, OutboxEvent) error {
		return errors.New("smtp fora do ar")
	})
	if err := worker.ProcessarLote(ctx); err != nil {
		t.Fatalf("erro inesperado no lote: %v", err)
	}
	var ev OutboxEvent
	env.db.First(&ev)
	if ev.Status != "PENDING" || ev.Attempts != 1 || ev.LastError != "smtp fora do ar" {
		t.Fatalf("estado após 1a falha inesperado: %+v", ev)
	}

	// 2a tentativa com sucesso -> marca PROCESSED
	worker.SetDespachar(func(context.Context, OutboxEvent) error { return nil })
	if err := worker.ProcessarLote(ctx); err != nil {
		t.Fatalf("erro inesperado no 2o lote: %v", err)
	}
	env.db.First(&ev)
	if ev.Status != "PROCESSED" || ev.ProcessedAt == nil {
		t.Fatalf("esperava status PROCESSED e ProcessedAt preenchido, obteve %+v", ev)
	}
}

func TestService_CacheFaturamentoEInvalidacao(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 10000}})
	fat1 := env.service.ObterFaturamento(ctx)
	if fat1.TotalPedidos != 1 || fat1.TotalFaturado != 11500 {
		t.Fatalf("esperava 1 pedido e 11500 centavos, obteve %+v", fat1)
	}

	// Insere direto no repositório (sem passar pelo service) para comprovar leitura do cache
	if err := env.repo.SalvarPedido(ctx, &Pedido{
		Cliente: "Direto",
		Status:  "CONFIRMADO",
		Itens:   []Item{{Nome: "Mouse", Preco: 5000}},
	}); err != nil {
		t.Fatalf("erro ao inserir direto: %v", err)
	}

	fatCacheado := env.service.ObterFaturamento(ctx)
	if fatCacheado.TotalPedidos != 1 || fatCacheado.TotalFaturado != 11500 {
		t.Fatalf("esperava retorno do cache (1 pedido, 11500), obteve %+v", fatCacheado)
	}

	// Novo pedido via service deve invalidar o cache imediatamente
	criarPedidoTeste(t, env.service, "Ana", []Item{{Nome: "Cabo", Preco: 2000}})
	fatAtualizado := env.service.ObterFaturamento(ctx)
	if fatAtualizado.TotalPedidos != 3 || fatAtualizado.TotalFaturado != 21500 {
		t.Fatalf("esperava cache invalidado (3 pedidos, 21500), obteve %+v", fatAtualizado)
	}
}
