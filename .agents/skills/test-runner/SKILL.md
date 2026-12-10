---
name: test-runner
description: "Executa testes automatizados, verificacoes de build, validacoes de containers Docker, painel web (Vite/React) e testes de endpoints para o projeto multi-tenant de API de pedidos, webhooks HMAC, importacao CSV, analytics, relatorio executivo, SSE e IA em Go (Gin, GORM, PostgreSQL/pgvector, BuscaWorker, RBAC, Tool Calling, MCP), front-end em web/ e pipeline ETL/RAG em Python. Use sempre que o usuario pedir para rodar testes, testar o projeto, validar alteracoes de codigo, checar se a aplicacao compila ou verificar rotas HTTP, webhooks, SSE, front-end e scripts Python."
---

test-runner
Skill para validar a integridade do projeto composto pela API multi-tenant em Go (api_gin/), pelo painel web (web/) e pelo pipeline de ETL/RAG em Python (etl_rag/).

Quando Usar
O usuario pedir para rodar os testes do projeto ou validar uma alteracao recente.
Antes de fazer commit ou push para garantir que Go, front-end e Python compilam e passam nos testes sem data race.
Quando houver duvida se os endpoints do Gin (incluindo webhooks HMAC /webhooks/pedidos/:provedor, /pedidos/importar-csv, /analytics/relatorio, SSE /ia/perguntar/stream e /auth/me), o isolamento multi-tenant (tenant_id), o BuscaWorker, o RBAC, o servidor MCP, o painel web/ ou os scripts Python estao funcionando corretamente.
Passos de Execucao
1. Verificar Ambiente e Seguranca
Confirme que esta na raiz do projeto ou na subpasta correta (api_gin/ para Go, web/ para o painel React/Vite, etl_rag/ para Python).
Nunca imprima ou exponha o conteudo de .env nem valores de GEMINI_API_KEY, DATABASE_URL, API_AUTH_KEYS, TENANT_PUBLIC_KEYS, WEBHOOK_SECRETS ou chaves/tokens de autenticacao nos logs ou respostas.
Para testes que dependem de container, verifique se o Docker esta ativo (docker compose ps) antes de rodar testes de integracao reais.
2. Validar a API em Go (api_gin/)
Verifique dependencias e analise estatica:

go vet ./...
go build ./...
Execute a suite completa de testes sem cache e com detector de concorrencia (-race), cobrindo isolamento multi-tenant (multi_tenant_test.go), webhooks HMAC (webhook_test.go), relatorio executivo e importacao CSV (relatorio_test.go), streaming SSE (sse_stream_test.go), BuscaWorker, RateLimiter, SemanticCache, repository, handlers, agent e mcp_server:

go test -v -race -count=1 ./...
3. Validar o Painel Web (web/)
Instale dependencias (se necessario) e valide o build de producao (TypeScript + Vite):

npm ci
npm run build
(Em ambiente local ja instalado, npm run build pode ser usado diretamente.)

4. Validar Endpoints HTTP, Webhooks, Relatorio, SSE, Multi-Tenancy, RBAC e MCP (Quando Solicitado Teste End-to-End)
Se a tarefa exigir testar rotas reais em execucao:

Suba as dependencias de infraestrutura (docker compose up -d) caso use PostgreSQL/pgvector.
Suba a aplicacao e aguarde as portas :8080 (Gin) e :8081 (MCP SSE) responderem.
Teste rotas sem custo de API externa primeiro:
GET /health deve retornar 200 com {"status":"UP"}.
GET /auth/me deve validar API Key (401 sem token) e retornar tenant_id e role ativos.
GET /pedidos, POST /pedidos, PATCH /pedidos/:id e DELETE /pedidos/:id devem exigir API Key valida (chave:tenant_id:role), validar payload (201, 200, 400, 404) e retornar 404 ao acessar recurso de outro tenant.
POST /pedidos/importar-csv deve exigir admin ou financeiro (403 para marketing), validar CSV com , ou ; e garantir idempotencia por (tenant_id, external_id).
POST /webhooks/pedidos/:provedor (generic, shopify, woocommerce) deve validar HMAC-SHA256 sobre rawBody (401 se invalido/adulterado), retornar 201 em pedido novo e 200 em reenvio idempotente (duplicado) sem duplicar Pedido nem OutboxEvent.
POST /eventos/busca deve exigir header X-Tenant-Key valido (401 se ausente/invalido), retornar 202 Accepted com termo valido e rejeitar termo maior que 100 caracteres com 400.
GET /analytics/tendencias deve validar RBAC (401 sem token, 403 para financeiro, 200 para marketing e admin) e retornar apenas dados do tenant da chave.
GET /analytics/relatorio deve exigir estritamente admin (403 para marketing e financeiro) e retornar agregacoes e PorCanal isolados por tenant_id.
GET /faturamento deve validar RBAC (403 para marketing, 200 para financeiro e admin) e manter cache isolado por tenant_id.
GET /swagger/index.html deve carregar a documentacao OpenAPI atualizada.
GET /sse na porta :8081 deve extrair tenant_id da API Key HTTP e expor obter_faturamento, obter_tendencias_busca e obter_relatorio_executivo.
Teste POST /ia/perguntar e POST /ia/perguntar/stream (Content-Type: text/event-stream, eventos status, delta, done, error) apenas se GEMINI_API_KEY estiver configurada e o usuario quiser validar a integracao externa.
Ao encerrar com Ctrl+C ou SIGTERM, verifique nos logs se o BuscaWorker drena a fila antes de fechar o PostgreSQL.
5. Validar Pipeline ETL/RAG em Python (etl_rag/)
Verifique a sintaxe dos scripts sem executar chamadas externas desnecessarias:

python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py
Execute os testes unitarios (incluindo isolamento multi-tenant e idempotencia por tenant):

python -m unittest test_rag.py -v
Se houver suite pytest, execute tambem pytest -v.

6. Reportar Resultado
Apresente um resumo objetivo contendo:

Quais comandos, suites, builds ou rotas foram executados.
O que passou e o que falhou (incluindo a mensagem de erro exata em caso de falha).
A causa provavel e o proximo passo sugerido caso algum teste quebre.
Cuidados e Armadilhas
Ordem do Graceful Shutdown: Nunca feche o banco antes de drenar o BuscaWorker, senao eventos em buffer serao perdidos ou causarao erro de conexao fechada.
Testes Go isolados: Testes unitarios de service, repository e handlers devem usar SQLite em memoria (:memory:) ou mocks injetados para nao alterar o banco de desenvolvimento.
Comandos no PowerShell (Windows): Ao testar endpoints via terminal Windows, prefira Invoke-RestMethod ou Invoke-WebRequest com aspas simples no -Body em vez de curl com escape de barras.
Rate Limiting e Retries: Ao rodar baterias repetidas contra /ia/perguntar, /ia/perguntar/stream, /webhooks/pedidos/:provedor ou /eventos/busca, considere os limites do RateLimiter (isolado por tenant_id + IP) para nao confundir 429 Too Many Requests com falha de aplicacao.

