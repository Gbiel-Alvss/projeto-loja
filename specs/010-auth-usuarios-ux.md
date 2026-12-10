# Spec 010 — Login Real (E-mail/Senha + JWT), Gestão de Equipe e UX por Cargo

## 1. Objetivo
Substituir o fluxo técnico de colar chaves no navegador por uma experiência completa de produto: **Login com E-mail e Senha (JWT)**, **Gestão de Equipe e Troca de Senha**, **carregamento automático das credenciais do SDK para o `admin`** na aba Integrações e **navegação adaptada automaticamente ao cargo** (`admin`, `financeiro`, `marketing`).

---

## 2. Regras de Segurança e Invariantes (Não Quebrar)
- **Compatibilidade retroativa:** `authRBACMiddleware` deve aceitar **JWT de usuário** (painel web) **e** continuar aceitando **`API_AUTH_KEYS`** (integrações server-to-server, MCP e testes existentes) em tempo constante.
- **Senha protegida com `bcrypt`:** `SenhaHash` deve ter `json:"-"` na struct e nunca aparecer em logs ou respostas HTTP.
- **Anti-enumeração e anti-força bruta:** `POST /auth/login` deve passar por `rateLimitMiddleware` e retornar sempre `401 Unauthorized` com mensagem genérica (`"credenciais inválidas"`) seja por e-mail inexistente, senha incorreta ou usuário desativado.
- **Isolamento Multi-Tenant:** Um `admin` só pode listar, criar ou desativar usuários do **próprio `tenant_id`** (`exigirTenantID(ctx)`). E-mails são únicos por `(tenant_id, email)` (ou globalmente no login quando sem tenant explícito).
- **Segredo JWT:** Assinar JWT com `HS256` usando `JWT_SECRET` (e `JWT_EXPIRATION_MINUTES`, padrão `60`). Nunca aceitar algoritmo `"none"`.

---

## 3. Parte 1 — Migration, Model e Autenticação JWT (`api_gin/`)

### 3.1. Migration `0010_usuarios` (`.up.sql` / `.down.sql`)
- Criar tabela `usuarios`:
  - `id`, `tenant_id`, `nome`, `email`, `senha_hash`, `role` (`admin` | `financeiro` | `marketing`), `ativo` (`BOOLEAN DEFAULT TRUE`), `created_at`, `updated_at`.
  - Índice único em `LOWER(email)` (ou `(tenant_id, LOWER(email))` se o login receber tenant opcional; preferir e-mail único global para o usuário digitar só e-mail + senha na tela de login).
- Atualizar `migrations_test.go`.

### 3.2. Configuração e Seed Inicial (`config.go`, `.env.example`, `main.go`, `scripts/novo_cliente.*`)
- Adicionar em `config.go` e `.env.example`:
  - `JWT_SECRET` (gerado automaticamente também nos scripts `novo_cliente.ps1` e `novo_cliente.sh`)
  - `JWT_EXPIRATION_MINUTES` (padrão `60`)
  - `ADMIN_EMAIL` e `ADMIN_PASSWORD` (opcionais para bootstrap inicial: no startup, se preenchidos e o e-mail ainda não existir, cria o primeiro usuário `admin` no tenant `default` de forma idempotente).

### 3.3. Endpoints de Autenticação, Equipe e Chaves (`auth_users.go`, `handlers.go`, `main.go`)
- **`POST /auth/login`** (público + rate limit): recebe `{email, senha}`, valida `bcrypt.CompareHashAndPassword`, emite JWT (`sub`, `tenant_id`, `role`, `nome`, `email`, `exp`, `iat`) e retorna `{token, expires_in, usuario: {id, nome, email, role, tenant_id}}`.
- **`GET /auth/me`** (autenticado): passa a retornar também `nome` e `email` quando autenticado via JWT (mantendo `tenant_id` e `role` para ambos JWT e API Key).
- **`POST /auth/alterar-senha`** (qualquer usuário autenticado via JWT): exige `{senha_atual, nova_senha}` (mínimo 8 caracteres), valida a senha atual e atualiza o hash `bcrypt`.
- **Gestão de Equipe (RBAC: `admin`):**
  - `GET /equipe/usuarios`: lista usuários do tenant (sem `senha_hash`).
  - `POST /equipe/usuarios`: cria usuário `{nome, email, senha, role}` no tenant do `admin`.
  - `PATCH /equipe/usuarios/:id`: ativa/desativa (`ativo`) ou altera `role` (impedindo o próprio `admin` de desativar a si mesmo).
- **Credenciais da Loja para o Painel (RBAC: `admin`):**
  - `GET /integracoes/chaves`: retorna `{tenant_id, tenant_public_key, webhook_secret_mascarado, webhook_secret_configurado}` para que a aba **Integrações** preencha o snippet do SDK automaticamente sem o usuário colar nenhuma chave.
- Regenerar Swagger em `api_gin/docs/`.

---

## 4. Parte 2 — Experiência de Login e Menu por Cargo (`web/`)
Seguindo rigorosamente a skill `slash-painel-ui` (Midnight Vault, linguagem de negócio sem jargão de dev):
1. **Tela de Login:**
   - Quando não houver token válido em `sessionStorage`, exibir tela limpa centralizada (card `#040406`, borda `#1c1d22`, título em `Playfair Display`) com campos **E-mail** e **Senha** e botão primário **Entrar**.
   - Se `VITE_DEMO_MODE=true`, oferecer link discreto *"Acesso avançado via API Key (Modo Demo)"* para manter compatibilidade com testes manuais de chaves.
   - Tratar `401` (token expirado) redirecionando suavemente para a tela de login com aviso claro.
2. **Sidebar adaptada ao cargo + Rodapé de Perfil:**
   - Exibir no rodapé da sidebar: **Nome do usuário**, **Cargo** (`Admin`, `Financeiro`, `Marketing`) e botões **Alterar Senha** (modal) e **Sair**.
   - **Menu por cargo:**
     - `admin`: **Visão Geral** (Relatório Executivo), **Pedidos**, **Assistente IA**, **Integrações** e **Equipe**.
     - `financeiro`: **Financeiro** (faturamento + KPIs de receita) e **Pedidos** (com Importar CSV).
     - `marketing`: **Demanda & Buscas** (tendências + oportunidades perdidas + perguntas de anúncios ML).
3. **Aba Integrações sem colagem manual:**
   - Carregar automaticamente `tenant_public_key` via `GET /integracoes/chaves` para montar a tag `<script>` do SDK pronta para copiar.
4. **Aba Equipe (`admin`):**
   - Tabela limpa dos usuários da loja com status (`Ativo`/`Inativo`), cargo, botão **"+ Novo Usuário"** (modal) e ação de ativar/desativar.

---

## 5. Testes e Critérios de Aceite (`api_gin/auth_users_test.go`)
1. **Login e JWT:** login com senha válida retorna `200` + JWT válido; senha errada, e-mail inexistente ou usuário inativo retornam `401` com a mesma mensagem genérica; JWT expirado ou com assinatura adulterada retorna `401`.
2. **RBAC via JWT:** validar que JWT `admin`, `financeiro` e `marketing` respeitam exatamente as mesmas travas (`403`) em `/analytics/relatorio`, `/faturamento`, `/analytics/tendencias`, `/equipe/usuarios` e `/integracoes/chaves`.
3. **Gestão de Equipe & Multi-Tenancy:** `admin` do `tenant_a` não consegue listar nem desativar usuário do `tenant_b` (`404`); `admin` não consegue desativar a própria conta (`400`).
4. **Alteração de senha:** valida `senha_atual`, rejeita senha curta (`< 8` chars) e permite novo login com a nova senha.
5. **Compatibilidade:** toda a suíte antiga usando `API_AUTH_KEYS` continua passando 100%.
6. **Validação completa:**
   - `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
   - `cd web && npm run build`
   - `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`