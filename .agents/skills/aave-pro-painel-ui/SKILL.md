---
name: aave-pro-painel-ui
description: "Aplicar ao criar, redesenhar ou ajustar componentes, layout, tabelas ou tokens em web/ seguindo o Design System Dark Pro (inspirado em pro.aave.com) com lucide-react e framer-motion."
---

# Design System do Painel (`web/`) — Dark Pro (ref. Aave Pro)

## 1. Paleta de Cores (Dark Neutro de Alta Legibilidade)
- **Canvas principal:** `#0A0A0C` (com brilho radial quase imperceptível `#151221` apenas no rodapé/borda inferior, sem poluir leitura).
- **Sidebar:** `#0D0D0F` com borda direita `1px solid #1E1E22`.
- **Card / Container de tabela:** `#131316` com borda `1px solid #1F1F24` e `rounded-2xl` (`16px`).
- **Superfície elevada / Pill ativa / Inputs:** `#1A1A1F` com borda `1px solid #26262C`.
- **Tipografia:**
  - Primária: `#FAFAFA`
  - Secundária / Subtítulos: `#A1A1AA`
  - Labels de tabela / Seções da sidebar (`11px` uppercase): `#71717A`
- **Acento contido:**
  - Badge/indicador de atividade: `#9896FF` (lavanda discreta, usar apenas em micro-detalhes como badge `PRO`, dot de status ou foco sutil).
  - Semântica: verde `#34D399` (pago/online), âmbar `#FBBF24` (pendente), vermelho `#F87171` (cancelado/erro).
  - **Emblemas de canal** (círculos `28px–32px` na tabela): cores discretas identificando `Mercado Livre`, `Shopee`, `Shopify`, `WooCommerce`, `Site (SDK)` e `Manual`.

## 2. Tipografia (100% Sans-Serif Geométrica — Sem Serifas)
- **Fonte:** `'Inter', 'Plus Jakarta Sans', system-ui, sans-serif`.
- **Hierarquia:**
  - Título da página: `28px` semibold `#FAFAFA` (`tracking: -0.02em`).
  - Números de KPI no cabeçalho: `22px–26px` semibold `#FAFAFA` com **`font-variant-numeric: tabular-nums`**.
  - Cabeçalhos de tabela: `11px` medium uppercase `#71717A` (`tracking: 0.05em`).
  - Célula de tabela em 2 níveis: linha 1 em `14px` medium `#FAFAFA`; linha 2 em `12px` regular `#71717A`.

## 3. Arquitetura de Layout (App Shell)
- **Sidebar esquerda fixa (`232px` no desktop, drawer no mobile):**
  - Topo: marca + pill discreta `PRO`.
  - Itens agrupados por micro-headers (`OPERAÇÃO`, `INTELIGÊNCIA`, `CONTA`) respeitando o cargo logado (`admin`, `financeiro`, `marketing`).
  - Item ativo: fundo `#1B1B20`, texto `#FAFAFA`, `rounded-lg`.
  - Rodapé: perfil compacto com Alterar Senha e Sair.
- **Topbar (`64px`):**
  - Campo de busca rápida (`rounded-full`, fundo `#131316`, borda `#222228`, hint `/` à direita) filtrando a visão atual.
  - Lado direito: botão circular `+` (ação rápida: Novo Pedido / Importar CSV) + pill de perfil (avatar com iniciais + nome/cargo + indicador verde Online).
- **Page Header com KPIs inline:**
  - Esquerda: Título da tela + descrição de 1 linha em `#A1A1AA`.
  - Direita: 2 ou 3 métricas principais lado a lado separadas por divisória vertical `1px solid #222228`.
- **Filter Bar (abaixo do header):**
  - Esquerda: segmented control (`rounded-full`, fundo `#131316`, item ativo `#232329`) + pills de filtro com ícone (`Canal`, `Período`, `Status`).
  - Direita: busca local compacta e ações secundárias (Exportar CSV, Imprimir PDF).

## 4. Bibliotecas, Regras e `@media print`
- Usar **`lucide-react`** (`strokeWidth={1.6}`) para todos os ícones (zero emojis) e **`framer-motion`** para transições sutis de abas e modais (respeitando `prefers-reduced-motion`).
- Nunca quebrar Login JWT, RBAC por cargo, streaming SSE (`AbortController`), Integrações ML/Shopee/SDK, Equipe nem `VITE_DEMO_MODE`.
- Preservar `@media print` em fundo `#FFFFFF` e texto escuro `#0F172A` no Relatório Executivo para exportação limpa em PDF.