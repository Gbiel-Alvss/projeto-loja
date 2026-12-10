---
name: test-runner
description: "Executa testes automatizados, verificacoes de build, validacoes de containers Docker e testes de endpoints para o projeto de API de pedidos e analytics em Go (Gin, GORM, PostgreSQL/pgvector, BuscaWorker, RBAC, Tool Calling, MCP) e pipeline ETL/RAG em Python. Use sempre que o usuario pedir para rodar testes, testar o projeto, validar alteracoes de codigo, checar se a aplicacao compila ou verificar rotas HTTP e scripts Python."
---

test-runner
Skill para validar a integridade do projeto composto pela API em Go (api_gin/) e pelo pipeline de ETL/RAG em Python (etl_rag/).

Quando Usar
O usuario pedir para rodar os testes do projeto ou validar uma alteracao recente.
Antes de fazer commit ou push para garantir que o codigo compila e passa nos testes sem data race.
Quando houver duvida se os endpoints do Gin, o BuscaWorker, o RBAC, o servidor MCP, o banco Postgres/pgvector ou os scripts Python estao funcionando corretamente.
Passos de Execucao
1. Verificar Ambiente e Seguranca
Confirme que esta na raiz do projeto ou na subpasta correta (api_gin/ para Go, etl_rag/ para Python).
Nunca imprima ou exponha o conteudo de .env nem valores de GEMINI_API_KEY, DATABASE_URL ou chaves/tokens de autenticacao nos logs ou respostas.
Para testes que dependem de container, verifique se o Docker esta ativo (docker compose ps) antes de rodar testes de integracao reais.
2. Validar a API em Go (api_gin/)
Verifique dependencias e analise estatica:

go vet ./...
go build ./...
Execute a suite completa de testes sem cache e com detector de concorrencia (-race), cobrindo BuscaWorker, RateLimiter, SemanticCache, repository, handlers e agent:

go test -v -race -count=1 ./...
3. Validar Endpoints HTTP, RBAC e MCP (Quando Solicitado Teste End-to-End)
Se a tarefa exigir testar rotas reais em execucao:

Suba as dependencias de infraestrutura (docker compose up -d) caso use PostgreSQL/pgvector.
Suba a aplicacao e aguarde as portas :8080 (Gin) e :8081 (MCP SSE) responderem.
Teste rotas sem custo de API externa primeiro:
GET /health deve retornar 200 com {"status":"UP"}.
GET /pedidos com paginacao deve retornar 200.
POST /pedidos, PATCH /pedidos/:id e DELETE /pedidos/:id devem validar payload e retornar status semanticos (201, 200, 400, 404).
POST /eventos/busca com termo valido deve retornar 202 Accepted e rejeitar termo maior que 100 caracteres com 400.
GET /analytics/tendencias deve validar RBAC (401 sem token, 403 para financeiro, 200 para marketing e admin).
GET /faturamento deve validar RBAC (403 para marketing, 200 para financeiro e admin).
GET /swagger/index.html deve carregar a documentacao OpenAPI atualizada.
GET /sse na porta :8081 deve abrir stream com evento endpoint e expor obter_faturamento e obter_tendencias_busca.
Teste POST /ia/perguntar apenas se GEMINI_API_KEY estiver configurada e o usuario quiser validar a integracao externa.
Ao encerrar com Ctrl+C ou SIGTERM, verifique nos logs se o BuscaWorker drena a fila antes de fechar o PostgreSQL.
4. Validar Pipeline ETL/RAG em Python (etl_rag/)
Verifique a sintaxe dos scripts sem executar chamadas externas desnecessarias:

python -m py_compile *.py
Se houver testes automatizados em Python, execute:

pytest -v
5. Reportar Resultado
Apresente um resumo objetivo contendo:

Quais comandos, suites ou rotas foram executados.
O que passou e o que falhou (incluindo a mensagem de erro exata em caso de falha).
A causa provavel e o proximo passo sugerido caso algum teste quebre.
Cuidados e Armadilhas
Ordem do Graceful Shutdown: Nunca feche o banco antes de drenar o BuscaWorker, senao eventos em buffer serao perdidos ou causarao erro de conexao fechada.
Testes Go isolados: Testes unitarios de service, repository e handlers devem usar SQLite em memoria (:memory:) ou mocks injetados para nao alterar o banco de desenvolvimento.
Comandos no PowerShell (Windows): Ao testar endpoints via terminal Windows, prefira Invoke-RestMethod ou Invoke-WebRequest com aspas simples no -Body em vez de curl com escape de barras.
Rate Limiting e Retries: Ao rodar baterias repetidas contra /ia/perguntar ou /eventos/busca, considere os limites do RateLimiter para nao confundir 429 Too Many Requests com falha de aplicacao.