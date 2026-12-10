---
name: slash-painel-ui
description: "Aplicar sempre ao criar, redesenhar ou revisar componentes, tokens CSS/Tailwind, gráficos ou layout em web/ para aplicar o Design System Midnight Vault (inspirado em Slash) com Teoria das Cores 60-30-10 e acessibilidade WCAG AA."
---

# Design System do Painel (`web/`) — Midnight Vault

Você é um engenheiro de UI aplicando o sistema visual **Midnight Vault** (inspirado na Slash: fundo quase preto, tipografia editorial de alto contraste e acento cobre/dourado cirúrgico), adaptado para um painel operacional B2B de e-commerce.

## 1. Teoria das Cores (60-30-10 + Acessibilidade)
- **60% Base (Fundos e Superfícies):**
  - `--color-obsidian: #08080a` (canvas da página)
  - `--color-onyx: #040406` (cards principais e blocos de gráfico)
  - `--color-carbon: #121317` (painéis elevados, inputs e dropdowns)
- **30% Estrutura e Texto (Hierarquia e Contraste >= 4.5:1):**
  - Bordas hairline (nunca drop-shadow): `--color-graphite: #1c1d22` (principal) e `--color-slate: #2e3038` (secundária)
  - Textos: `--color-bone: #e2e3e9` (corpo padrão — nunca `#ffffff` em parágrafos longos), `--color-fog: #9194a1` (labels, navegação inativa), `--color-steel: #777a88` (placeholders e bordas sutis)
- **10% Acento e Ação:**
  - `--color-paper-white: #ffffff` com texto `#000000`: **exclusivo** para o botão primário principal da tela (ação mais importante) e estado ativo de navegação.
  - `--color-copper: #cc9166`: **única** cor cromática de marca, reservada para eyebrows/categorias (`13px` semibold) e links editoriais — nunca usar em botões preenchidos ou blocos grandes.
  - **Gilded Gradient** (`linear-gradient(103deg, #ae9357, #fff0cc 40%, #ae9357 70%, rgba(189, 157, 79, 0))`): **exclusivo** para linhas/barras de gráficos e visualizações financeiras.
- **Cores Semânticas Dessaturadas (sempre acompanhadas de texto ou ícone):**
  - Sucesso (`pago` / `UP`): borda/texto verde sálvia dessaturado (`#6ee7b7` / borda `rgba(110, 231, 183, 0.35)`), fundo transparente.
  - Atenção (`pendente` / `pendente_confirmacao`): cobre/âmbar (`#cc9166` / borda `rgba(204, 145, 102, 0.4)`).
  - Erro/Bloqueio (`cancelado` / `403` / `503`): coral dessaturado (`#fca5a5` / borda `rgba(252, 165, 165, 0.35)`).

## 2. Tipografia (Colisão Serif + Sans)
- **Display / Títulos e Números de KPI (`>= 28px`):** `'Playfair Display', 'DM Serif Display', Georgia, serif` (substituto gratuito da Ivy Presto), peso `400`/`500`, tracking `+0.01em`. Usar nos títulos principais e nos valores em destaque dos KPIs (`28px–44px`).
- **UI Sans (`< 28px`):** `'Inter', system-ui, sans-serif`.
  - Corpo padrão: `14px–16px` em `#e2e3e9`.
  - Eyebrows de seção: `13px` peso `600` em `#cc9166` ou `#9194a1`.
- **Alinhamento Numérico:** Todo valor em `R$`, ID, quantidade e porcentagem em tabelas ou KPIs deve usar `font-variant-numeric: tabular-nums`.

## 3. Formas, Bordas e Layout de Dashboard
- **Raios de borda:** `9999px` (pill) para botões, inputs, tags e badges de status; `10px` para cards; `2px` para indicador de aba/navegação.
- **Zero sombras pesadas:** Elevar elementos apenas por degrau de superfície (`#08080a` -> `#040406` -> `#121317`) e borda `1px solid #1c1d22`.
- **Tabelas densas:** Fundo transparente, linhas separadas apenas por `border-bottom: 1px solid #1c1d22`, cabeçalho em `#9194a1` (`13px–14px`) e valores numéricos alinhados à direita.
- **Container do painel:** `max-width: 1216px` centralizado, espaçamento compacto entre blocos (`16px`–`32px`).

## 4. Proibições ("Anti-Slop")
- Nunca usar gradientes roxos, azuis neon ou fundo colorido atrás de cards comuns.
- Nunca usar `#ffffff` como botão primário mais de uma vez na mesma dobra de tela (ações secundárias usam botão Ghost: fundo transparente + borda `1px solid #ffffff` ou `#2e3038`).
- Nunca usar emojis decorativos em títulos de seção, abas ou botões.
- Nunca quebrar lógica de API, `sessionStorage`, streaming SSE (`AbortController`), RBAC (`403`) ou `VITE_DEMO_MODE`.

## 5. Regra Obrigatória de Impressão (`@media print`)
- No `RelatorioExecutivoTab.tsx` / `index.css`, `@media print` deve **obrigatoriamente** inverter para fundo `#ffffff`, texto `#0f172a` e bordas `#cbd5e1`, ocultando barra de navegação, inputs de sessão e botões de ação para gerar PDF limpo.