---
name: aave-landing-ui
description: "Aplicar ao criar ou refinar a landing page institucional em landing/ com estética arquitetônica clara inspirada em aave.com, animações Framer Motion e posicionamento B2B de implantação dedicada (não SaaS)."
---

# Design System da Landing Page (`landing/`) — Clean Institutional (ref. Aave)

## 1. Posicionamento Comercial (Obrigatório)
- **Implantação Dedicada B2B, NÃO SaaS genérico:** Nunca incluir tabelas de planos "Free / Pro / Enterprise", "Comece grátis por 14 dias" nem cobrança por cartão.
- **CTAs principais:** **"Agendar Demonstração"** / **"Solicitar Implantação"** (ação principal) e **"Acessar Painel"** (link secundário apontando para `VITE_APP_URL`).
- **Linguagem clara de negócio:** Falar de receita por canal, vendas perdidas na busca, automação de Mercado Livre/Shopee e controle total dos dados — sem despejar jargão de código cru na headline.

## 2. Paleta e Teoria das Cores (60-30-10 — Claro Arquitetônico)
- **60% Base (Canvas e Respiro):** `#FFFFFF` (fundo principal) e `#F7F7F8` (superfícies suaves e faixas alternadas).
- **30% Estrutura e Tipografia:** `#0B0B0D` (títulos e texto principal), `#52525B` (parágrafos e subtítulos), `#E4E4E7` (bordas hairline `1px` e linhas de grid).
- **10% Acento e Contraste:**
  - Botão primário em pill (`rounded-full`): fundo `#0B0B0D` com texto `#FFFFFF` (hover `#27272A`).
  - Acento cromático único e contido: `#2563EB` (ou `#0F766E` esmeralda técnico) usado apenas em indicadores sutis, badges de destaque e elementos gráficos — nunca em blocos gigantes gritantes.
  - **Contraste de Produto:** Os mockups interativos do painel dentro da landing page usam a estética escura **Midnight Vault (`#08080a` / `#040406` / `#cc9166`)**, criando um contraste editorial forte sobre o fundo branco.

## 3. Tipografia, Espaçamento e Movimento
- **Fonte:** `'Plus Jakarta Sans', 'Inter', system-ui, sans-serif` (Google Fonts).
  - Headlines Hero: `48px–72px`, peso `600`, `letter-spacing: -0.03em`, `line-height: 1.05`.
  - Números e métricas de destaque com `font-variant-numeric: tabular-nums`.
- **Respiro generoso:** Container `max-width: 1200px`, seções espaçadas com `96px–128px` no desktop e divisórias finas (`1px solid #E4E4E7`).
- **Bibliotecas recomendadas:**
  - **`framer-motion`:** animações sutis de entrada (`opacity` + `y: 16 -> 0`, `duration: 0.45`, easing `[0.16, 1, 0.3, 1]`), respeitando `useReducedMotion()` / `prefers-reduced-motion`. Nunca usar animações exageradas ou bounce.
  - **`lucide-react`:** ícones finos (`strokeWidth={1.5}`), nunca emojis decorativos.