---
trigger: model_decision
description: "Aplicar ao criar, alterar ou revisar ferramentas de IA (tool/function calling), servidor MCP, prompts do Gemini em api_gin/ ou pipeline de ETL e chunking de RAG em etl_rag/."
---

# Regras de Ferramentas de IA, MCP e RAG

## 1. Declaração de Tools (`api_gin/agente.go` e `api_gin/mcp_server.go`)
- **Nomenclatura clara:** Use nomes de ferramentas no padrão `verbo_recurso` em `snake_case` (ex: `obter_faturamento`, `obter_tendencias_busca`, `listar_pedidos_cliente`).
- **Descrições orientadas ao LLM:** Toda tool deve ter uma `description` objetiva explicando **quando usar**, **o que retorna** e **quais parâmetros são opcionais ou obrigatórios**, evitando ambiguidade entre ferramentas parecidas.
- **Schemas estritos e defaults seguros:** Defina tipos, `properties` e formatos esperados (datas em `YYYY-MM-DD`, valores monetários em `int64` centavos — nunca `float64`) diretamente no schema da tool. Ao deserializar `chamada.Function.Arguments` com `json.Unmarshal`, aplique defaults e tetos seguros (ex: `dias=7`, `limite=10` com teto máximo `50` em `obter_tendencias_busca`).
- **Delegação obrigatória:** As funções executadas pelas tools em `agente.go` e `mcp_server.go` devem chamar a camada `service` injetada — nunca faça queries diretas ao banco nem importe SQL dentro do agente ou do MCP.

## 2. Segurança, RBAC e Isolamento (Setores Internos vs. Client-Side)
- **Separação de catálogos por papel (RBAC):** Mantenha catálogos de tools isolados por perfil de acesso:
  - **Client-Side (Atendimento):** apenas consulta de políticas (RAG) e status do próprio pedido. Nunca exponha tools financeiras ou analíticas.
  - **Financeiro / Admin:** acesso a `obter_faturamento`.
  - **Marketing / Admin:** acesso a `obter_tendencias_busca`.
- **Sem SQL arbitrário ou acesso ao sistema:** Nunca exponha tools que aceitem queries SQL geradas pelo LLM, executem comandos de sistema operacional ou leiam arquivos arbitrários. Toda consulta deve passar por métodos parametrizados em `repository`.
- **Proteção em ações destrutivas ou financeiras:** Operações de escrita crítica (ex: cancelar pedido, atualizar status) devem validar regras de negócio no `service` e exigir parâmetros explícitos (como `pedido_id`), nunca adivinhando IDs.

## 3. Resiliência, Contexto e Controle de Loop (`api_gin/ai_client.go` e `api_gin/agente.go`)
- **Preservação do `thought_signature`:** Nunca remova o campo `ExtraContent` (`extra_content`) de `Message` e `ToolCall` em `models.go`, pois os modelos Gemini exigem essa assinatura nos turnos seguintes de Tool Calling.
- **Limite de iterações (Anti-Loop):** Todo ciclo de *function calling* deve ter um limite máximo de chamadas encadeadas (ex: máximo de 5 turnos por pergunta) para evitar loops infinitos e gasto excessivo de tokens.
- **Erros estruturados para o LLM:** Se uma tool falhar (ex: pedido não encontrado, JSON de argumentos inválido), retorne um JSON estruturado explicando o erro (ex: `{"erro": "argumentos inválidos"}`) em vez de estourar `panic` ou retornar string vazia.
- **Contexto, Retries e Logs:** Toda chamada em `ai_client` deve usar `http.NewRequestWithContext(ctx, ...)`, `Timeout` explícito, `defer resp.Body.Close()` e retry com backoff apenas para falhas transitórias (`429` e `503`). Registre chamadas de tools com `log/slog` (sem logar chaves de API ou dados pessoais sensíveis como CPF/telefone).
- **Testes isolados:** Todo teste em `agent_test.go` deve usar fakes/mocks injetados e validar tanto sucesso quanto JSON inválido e defaults, rodando limpo com `go test -race ./...`.

## 4. Pipeline de ETL e Chunking para RAG (`etl_rag/`)
- **Chunking consistente:** Mantenha tamanho de chunk e *overlap* configuráveis em constantes no topo do script (padrão inicial recomendado: `500–800` tokens/caracteres equivalentes com `10%–15%` de *overlap*) e respeite quebras semânticas (parágrafos, títulos ou itens de produto) antes de cortar texto no meio de palavras/frases.
- **Metadados obrigatórios:** Todo chunk gerado deve carregar metadados mínimos para filtragem e rastreabilidade (ex: `source`, `categoria`, `chunk_index`, `updated_at`).
- **Idempotência:** Rodar o pipeline de ETL mais de uma vez sobre o mesmo arquivo/fonte não deve duplicar chunks no `pgvector` (use hash `SHA-256` do conteúdo para *upsert* e evite chamadas repetidas de embedding para documentos inalterados).
- **Consistência de modelo e timeouts:** Use `timeout` explícito nas requisições HTTP do Python e garanta que o modelo/dimensão de embedding da consulta online seja exatamente o mesmo usado na ingestão (`gemini-embedding-001`).
- **Prevenção de alucinação no RAG:** Quando a busca vetorial não retornar resultados relevantes acima do limiar de similaridade, o contexto passado ao agente deve indicar explicitamente que não há informação cadastrada — instruindo a IA a informar o usuário em vez de inventar preços, políticas ou dados da loja.