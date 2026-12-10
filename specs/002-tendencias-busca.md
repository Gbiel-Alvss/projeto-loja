### Spec: Ingestão Assíncrona e Análise de Tendências de Busca

**Objetivo:** Capturar o que os visitantes procuram no site sem impactar a navegação e permitir que o setor de Marketing/Comercial consulte tendências e lacunas de estoque via API, Agente IA e MCP.

### Requisitos Funcionais (RF)

* **RF01 (Ingestão):** Disponibilizar `POST /eventos/busca` recebendo `termo` (obrigatório), `resultados_encontrados` (inteiro `>= 0`) e `categoria` (opcional).
* **RF02 (Normalização):** O `service` deve limpar espaços extras e converter o `termo` para minúsculas antes de persistir, evitando fragmentação entre `"Teclado"` e `" teclado "`.
* **RF03 (Consulta Analítica):** Disponibilizar `GET /analytics/tendencias` com query params opcionais (`dias`, padrão `7`; `limite`, padrão `10`; `sem_resultado`, booleano para filtrar apenas buscas com `0` resultados).
* **RF04 (Tool Calling & MCP):** Expor a ferramenta `obter_tendencias_busca` no `agent` e no `mcp_server`, permitindo à IA filtrar por período e por termos sem resultado.

### Requisitos Não Funcionais (RNF)

* **RNF01 (Baixa Latência):** O `POST /eventos/busca` não pode esperar a escrita no PostgreSQL; após validar o JSON, deve enviar o evento para um `channel` com buffer em Go e responder `202 Accepted` imediatamente.
* **RNF02 (Graceful Shutdown):** No desligamento do servidor, o canal de eventos deve ser fechado e drenado pelo worker antes de encerrar a conexão com o banco, evitando perda dos últimos eventos na fila.
* **RNF03 (Segurança e Limites):** O campo `termo` deve ter limite máximo de tamanho (ex.: `max=100` na tag `binding`) e rate limiting no endpoint de ingestão para evitar flood no banco. A consulta `GET /analytics/tendencias` exige autenticação com permissão `marketing` ou `admin`.
* **RNF04 (Indexação):** A tabela `evento_buscas` deve possuir índice composto ou índices em `created_at` e `termo` para que as agregações (`GROUP BY`) não degradem com o crescimento do banco.

### Modelagem e Contratos

* **Struct de Banco (`EventoBusca`):** `ID` (`uint`, `primaryKey`), `Termo` (`string`, `gorm:"index;size:100;not null"`), `ResultadosEncontrados` (`int`, `gorm:"not null"`), `Categoria` (`string`, `gorm:"size:50"`), `CreatedAt` (`time.Time`, `gorm:"index"`).
* **Payload `POST /eventos/busca`:**
```json
{
  "termo": "teclado mecanico sem fio",
  "resultados_encontrados": 0,
  "categoria": "perifericos"
}

```


* **Resposta `GET /analytics/tendencias` (`200 OK`):**
```json
[
  {
    "termo": "teclado mecanico sem fio",
    "total_buscas": 42,
    "media_resultados": 0
  }
]

```



---

