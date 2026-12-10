# Regras de Segurança e Integridade do Projeto

## 1. Segredos e Configuração
- Nunca escreva `GEMINI_API_KEY`, `DATABASE_URL`, tokens JWT/API Keys ou segredos de webhook no código-fonte ou em logs.
- Mantenha `.env`, `*.db`, volumes locais de banco e pastas pessoais de IDE (`.idea/`, `.vscode/`) no `.gitignore`.
- Sempre atualize `api_gin/.env.example` (sem valores reais) ao adicionar novas variáveis de ambiente.
- Valide variáveis obrigatórias no boot (`config.go`), falhando antes de abrir portas HTTP.

## 2. Controle de Acesso (RBAC) e Rate Limiting
- Toda rota analítica, administrativa ou de custo externo (`/faturamento`, `/analytics/tendencias`, `/ia/perguntar`) exige autenticação (`401` sem token válido) e verificação de papel (`403` quando o perfil não tem acesso: `financeiro` vs. `marketing` vs. `admin`).
- Mantenha `RateLimiter` ativo em `POST /ia/perguntar` e `POST /eventos/busca` para evitar abuso de cota da LLM e flood de escrita no banco.
- Nunca configure CORS com `*` em produção; libere apenas os domínios autorizados.

## 3. Validação de Entrada, Erros e Banco de Dados
- Valide payloads com `binding` (incluindo limites como `max=100` em `EventoBuscaRequest.Termo`).
- Aplique tetos seguros em query params e argumentos de tools (ex.: `limite <= 50` em `/analytics/tendencias` e `obter_tendencias_busca`).
- Use exclusivamente queries parametrizadas do GORM com `WithContext(ctx)` e valores financeiros em `int64` centavos.
- Nunca exponha `err.Error()` interno de banco, rede ou provedor de IA em respostas HTTP `500`; registre nos logs estruturados (`log/slog`) com `Request-ID` e devolva mensagem genérica ao cliente.

## 4. Concorrência, Rede e Shutdown
- Sempre defina `Timeout` explícito em clientes HTTP (Go e Python `requests`) e feche `resp.Body.Close()` com `defer`.
- Mantenha `BuscaWorker` não-bloqueante no caminho HTTP e seguro contra envio após encerramento.
- Nunca altere a ordem do graceful shutdown que drena o `BuscaWorker` antes de fechar o PostgreSQL.

## 5. Agentes de IA e MCP
- Exponha em `agent` e `mcp_server` apenas ferramentas de leitura/ação estritamente necessárias ao domínio da loja.
- Proíba ferramentas que executem comandos de sistema ou acessem arquivos arbitrários.