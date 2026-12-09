# Regras de Segurança do Projeto

## 1. Segredos e Variáveis de Ambiente
- Nunca escreva chaves de API (`GEMINI_API_KEY`), `DATABASE_URL`, tokens ou senhas no código-fonte.
- Mantenha `.env`, `*.db`, volumes locais e arquivos de IDE (`.idea/`, `.vscode/`) no `.gitignore`.
- Documente novas variáveis apenas no `.env.example` com valores vazios ou fictícios.
- Valide todas as variáveis obrigatórias no boot (`config.go`), abortando a inicialização caso alguma falte.

## 2. Autenticação, Rate Limit e Erros
- Exija autenticação (API Key ou JWT) nas rotas `/faturamento` e `/ia/perguntar`.
- Aplique rate limiting em `/ia/perguntar` para evitar abuso de cota da LLM.
- Nunca retorne `err.Error()` cru de banco, rede ou provedor de IA ao cliente em erros `500`; registre nos logs estruturados (`log/slog`) com `Request-ID` e devolva mensagem genérica ao cliente.
- Nunca registre segredos ou cabeçalhos `Authorization` nos logs.

## 3. Validação de Entrada e Banco de Dados
- Valide todo payload de entrada com struct tags (`binding:"required"`).
- Converta e valide parâmetros de rota/query (`id`, `page`, `limit`) antes de consultar o banco.
- Use exclusivamente queries parametrizadas do GORM com `WithContext(ctx)`; nunca concatene entrada do usuário em SQL.
- Oculte campos internos de banco das respostas JSON com `json:"-"`.
- Armazene e calcule valores financeiros em `int64` (centavos).

## 4. Rede, Contexto e Ciclo de Vida
- Propague `context.Context` até todas as chamadas externas (`http.NewRequestWithContext`) e queries (`db.WithContext`).
- Defina `Timeout` explícito em todo cliente HTTP (Go e `requests` no Python) e feche sempre `resp.Body.Close()`.
- Use graceful shutdown no servidor HTTP para não interromper requisições nem corromper conexões ao desligar.

## 5. Agentes de IA, Tool Calling e MCP
- Exponha apenas ferramentas estritamente necessárias ao escopo da loja no `agent` e no `mcp_server`.
- Mantenha limite máximo de iterações no loop de Tool Calling do agente.
- Proíba ferramentas que executem comandos de sistema operacional ou acessem arquivos arbitrários.