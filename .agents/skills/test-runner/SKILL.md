---
name: test-runner
description: "Executa testes automatizados, verificacoes de build e validacoes de endpoints para a API em Go e scripts ETL/RAG em Python."
---

Quando Usar
O usuario pedir para rodar os testes do projeto ou validar uma alteracao recente.
Antes de fazer commit ou push para garantir que o codigo compila e passa nos testes.
Quando houver duvida se os endpoints do Gin, o servidor MCP ou os scripts Python estao respondendo corretamente.
Passos de Execucao
1. Verificar Ambiente e Seguranca
Confirme que esta na raiz do projeto ou na subpasta correta (api_gin/ para Go, etl_rag/ para Python).
Nunca imprima ou exponha o conteudo de .env nem valores de GEMINI_API_KEY nos logs ou respostas.
Para testes que chamam a LLM ou geram embeddings externos, verifique apenas se a variavel GEMINI_API_KEY esta definida no ambiente antes de executar.
2. Validar a API em Go (api_gin/)
Verifique dependencias e compilacao sem gerar binarios soltos no diretorio:

go vet ./...
go build ./...
Execute a suite de testes unitarios em modo verboso:

go test -v ./...
Se todos os testes unitarios passarem e o ambiente suportar CGO, valide tambem condicoes de corrida:

go test -race ./...
3. Validar Endpoints HTTP e MCP (Quando Solicitado Teste End-to-End)
Se a tarefa exigir testar rotas reais em execucao:

Suba o servidor em segundo plano e aguarde a porta :8080 (Gin) e :8081 (MCP SSE) responderem.
Teste primeiro rotas sem custo de API externa:
GET /health deve retornar 200 com {"status":"UP"}.
GET /pedidos deve retornar 200 com lista JSON.
GET /faturamento deve retornar 200 com totais consistentes.
POST /pedidos com payload invalido deve retornar 400.
GET /sse na porta :8081 deve abrir stream com evento endpoint.
Teste POST /ia/perguntar apenas se GEMINI_API_KEY estiver configurada e o usuario quiser validar a integracao externa.
Encerre o processo do servidor ao finalizar para nao deixar portas presas.
4. Validar Scripts Python (etl_rag/)
Verifique a sintaxe dos scripts sem executar chamadas externas desnecessarias:

python -m py_compile chunker.py buscador.py testes_vetor.py
Execute o script de chunking local (chunker.py) e confirme que os chunks sao gerados sem erros a partir de politicas.txt.

Caso existam testes com pytest, execute pytest -v.

5. Reportar Resultado
Apresente um resumo objetivo contendo:

Quais comandos ou rotas foram executados.
O que passou e o que falhou (incluindo a mensagem de erro exata em caso de falha).
A causa provavel e o proximo passo sugerido caso algum teste quebre.
Cuidados e Armadilhas
Variavel global de banco (db) nos testes Go: O go test nao executa a funcao main(). Se um teste chamar funcoes que acessam o GORM sem inicializar o banco, ocorrera panic por ponteiro nulo. Testes unitarios puros devem validar logica isolada ou inicializar um banco SQLite em memoria (:memory:).
Banco local sujo: Evite rodar testes end-to-end que alterem o pedidos.db de desenvolvimento sem avisar ou limpar os dados criados.
Comandos no PowerShell (Windows): Ao testar endpoints via terminal Windows, prefira Invoke-RestMethod ou Invoke-WebRequest com aspas simples no -Body em vez de curl com escape complexo de barras.