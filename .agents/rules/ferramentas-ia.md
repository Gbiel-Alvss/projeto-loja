---
trigger: model_decision
description: "Aplicar ao criar, alterar ou revisar ferramentas de IA (tool/function calling), servidor MCP, prompts do Gemini em api_gin/ ou pipeline de ETL e chunking de RAG em etl_rag/."
---

# Regras de Ferramentas de IA, MCP e RAG

## 1. Declaração de Tools (`api_gin/agente.go` e `api_gin/mcp_server.go`)
- **Nomenclatura clara:** Use nomes de ferramentas no padrão `verbo_recurso` em `snake_case` (ex: `consultar_faturamento`, `listar_pedidos_cliente`, `criar_pedido`).
- **Descrições orientadas ao LLM:** Toda tool deve ter uma `description` objetiva explicando **quando usar**, **o que retorna** e **quais parâmetros são obrigatórios**, evitando ambiguidade entre ferramentas parecidas.
- **Schemas estritos:** Defina tipos, campos obrigatórios (`required`) e formatos esperados (ex: datas em `YYYY-MM-DD`, valores numéricos em float/centavos) diretamente no schema da tool.
- **Delegação obrigatória:** As funções executadas pelas tools em `agente.go` devem chamar `service.go` — nunca faça queries diretas ao banco dentro de `agente.go` ou `mcp_server.go`.

## 2. Segurança e Isolamento (Admin Financeiro vs. Client-Side)
- **Separação de catálogos de tools:** Mantenha listas de ferramentas estritamente separadas para o agente **Admin (Financeiro)** e o agente **Client-Side (Atendimento)**. Ferramentas financeiras, de faturamento global ou de escrita administrativa NUNCA devem ser registradas na sessão do cliente.
- **Sem SQL arbitrário:** Nunca exponha uma tool que aceite queries SQL geradas pelo LLM. Toda consulta deve passar por métodos parametrizados e pré-definidos em `repository.go`.
- **Proteção em ações destrutivas ou financeiras:** Operações de escrita crítica (ex: cancelar pedido, estornar pagamento, alterar preço) devem validar regras de negócio no `service.go` e exigir parâmetros explícitos (como `pedido_id`), nunca adivinhando IDs.

## 3. Resiliência e Controle de Loop (`api_gin/ai_client.go` e `api_gin/config.go`)
- **Limite de iterações (Anti-Loop):** Todo ciclo de *function calling* deve ter um limite máximo de chamadas encadeadas (ex: máximo de 5 turnos por pergunta) para evitar loops infinitos e gasto excessivo de tokens na API do Gemini.
- **Erros estruturados para o LLM:** Se uma tool falhar (ex: pedido não encontrado, parâmetro inválido), retorne um JSON estruturado explicando o erro (ex: `{"erro": "pedido 999 não encontrado"}`) em vez de estourar `panic` ou retornar string vazia — assim o modelo consegue responder ao usuário com clareza sem ficar tentando a mesma chamada repetidamente.
- **Timeouts e logs:** Toda chamada à API do Gemini e às tools MCP deve respeitar `context.Context` com timeout e registrar em log qual tool foi chamada (sem logar chaves de API ou dados sensíveis).

## 4. Pipeline de ETL e Chunking para RAG (`etl_rag/`)
- **Chunking consistente:** Mantenha tamanho de chunk e *overlap* configuráveis em constantes no topo do script (padrão inicial recomendado: `500–800` tokens/caracteres equivalentes com `10%–15%` de *overlap*) e respeite quebras semânticas (parágrafos, títulos ou itens de produto) antes de cortar texto no meio de frases.
- **Metadados obrigatórios:** Todo chunk gerado deve carregar metadados mínimos para filtragem e rastreabilidade (ex: `source`, `categoria`, `chunk_index`, `updated_at`).
- **Idempotência:** Rodar o pipeline de ETL mais de uma vez sobre o mesmo arquivo/fonte não deve duplicar chunks no banco vetorial (use hash do conteúdo ou chave determinística para *upsert*).
- **Prevenção de alucinação no RAG:** Quando a busca vetorial não retornar resultados relevantes acima do limiar de similaridade, o contexto passado ao agente deve indicar explicitamente que não há informação cadastrada — instruindo a IA a informar o usuário em vez de inventar preços, políticas ou dados da loja.