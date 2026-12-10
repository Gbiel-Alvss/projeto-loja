package main

import (
	"context"
	"testing"
	"time"
)

func TestRepository_SalvarEventosEBuscarTendencias(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	// Lote vazio não deve falhar
	if err := env.repo.SalvarEventos(ctx, nil); err != nil {
		t.Fatalf("erro inesperado ao salvar lote vazio: %v", err)
	}

	agora := time.Now()
	antigo := agora.Add(-10 * 24 * time.Hour)

	eventos := []EventoBusca{
		{Termo: "teclado mecanico", ResultadosEncontrados: 10, Categoria: "perifericos", CreatedAt: agora.Add(-1 * time.Hour)},
		{Termo: "teclado mecanico", ResultadosEncontrados: 6, Categoria: "perifericos", CreatedAt: agora.Add(-2 * time.Hour)},
		{Termo: "teclado mecanico", ResultadosEncontrados: 8, Categoria: "perifericos", CreatedAt: agora.Add(-3 * time.Hour)},
		{Termo: "cadeira ergonomica", ResultadosEncontrados: 0, Categoria: "moveis", CreatedAt: agora.Add(-1 * time.Hour)},
		{Termo: "cadeira ergonomica", ResultadosEncontrados: 0, Categoria: "moveis", CreatedAt: agora.Add(-2 * time.Hour)},
		{Termo: "monitor oled", ResultadosEncontrados: 0, Categoria: "monitores", CreatedAt: agora.Add(-30 * time.Minute)},
		// Registro fora da janela de 7 dias
		{Termo: "mouse antigo", ResultadosEncontrados: 0, Categoria: "perifericos", CreatedAt: antigo},
	}

	if err := env.repo.SalvarEventos(ctx, eventos); err != nil {
		t.Fatalf("falha ao salvar eventos de busca: %v", err)
	}

	// Top 2 tendências gerais nos últimos 7 dias
	tendencias, err := env.repo.BuscarTendencias(ctx, 7, 2, false)
	if err != nil {
		t.Fatalf("falha ao buscar tendências gerais: %v", err)
	}
	if len(tendencias) != 2 {
		t.Fatalf("esperava 2 tendências (limit=2), obteve %d: %+v", len(tendencias), tendencias)
	}
	if tendencias[0].Termo != "teclado mecanico" || tendencias[0].TotalBuscas != 3 || tendencias[0].MediaResultados != 8 {
		t.Fatalf("primeira tendência inesperada: %+v", tendencias[0])
	}
	if tendencias[1].Termo != "cadeira ergonomica" || tendencias[1].TotalBuscas != 2 || tendencias[1].MediaResultados != 0 {
		t.Fatalf("segunda tendência inesperada: %+v", tendencias[1])
	}

	// Apenas buscas sem resultado nos últimos 7 dias
	semResultado, err := env.repo.BuscarTendencias(ctx, 7, 10, true)
	if err != nil {
		t.Fatalf("falha ao buscar tendências sem resultado: %v", err)
	}
	if len(semResultado) != 2 {
		t.Fatalf("esperava 2 termos sem resultado nos últimos 7 dias, obteve %d: %+v", len(semResultado), semResultado)
	}
	if semResultado[0].Termo != "cadeira ergonomica" || semResultado[0].TotalBuscas != 2 {
		t.Fatalf("primeiro termo sem resultado inesperado: %+v", semResultado[0])
	}
	if semResultado[1].Termo != "monitor oled" || semResultado[1].TotalBuscas != 1 {
		t.Fatalf("segundo termo sem resultado inesperado: %+v", semResultado[1])
	}
}
