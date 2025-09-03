# Go ETL Neoway

Pipeline de ETL baseado no padrão **Medallion Architecture**, com camadas **Bronze → Silver → Gold** e suporte a **DLQ** (Dead Letter Queue).

---

## 📐 Arquitetura do ETL

- **Bronze**  
  Ingestão bruta linha a linha, registrando *batches* e preservando os dados originais.

- **Silver**  
  Normalização tipada conforme **schema YAML**, higienização, idempotência e snapshots.

- **Gold**  
  Publicação consolidada para consumo analítico (*upsert/snapshot*).

- **DLQ**  
  Armazena registros que falharam em qualquer etapa, junto com payload e erro, permitindo reprocessamento.

---

## 🧹 Higienização e Padronização de Dados

- **Strings gerais**  
  - Trim  
  - Remoção de aspas  
  - Conversão para **CAIXA ALTA**  
  - Normalização Unicode (remoção de acentos)

- **Decimais (pt-BR)**  
  - Remove separadores de milhar  
  - Converte vírgula em ponto

- **Emitente**  
  - Normaliza sufixos (SA, LTDA, EI)  
  - Remove pontuação e redundâncias  
  - Elimina duplicidades e sufixos como “ME/EI”

- **Categoria**  
  - Normalização para categorias canônicas (ex.: `ALIMENTACAO`, `ENERGIA`, `TELECOM`)  
  - Mapeamento de sinônimos  
  - Correção de *typos* usando distância de Levenshtein

- **Identificadores (documento, contrato, fatura)**  
  - Apenas caracteres alfanuméricos  
  - **CAIXA ALTA**  
  - Remoção de acentos e símbolos não permitidos

> Implementação principal: `internal/util/sanitize.go`  
> Aplicação: `internal/transform/transform.go`

---

## 🗄️ Tabelas SQL

Definições completas em [`docs/COMPILACAO_ETL.md`](docs/COMPILACAO_ETL.md).  
Schema principal em [`internal/storage/sql/postgres/001_schema.sql`](internal/storage/sql/postgres/001_schema.sql).

### Bronze

**batches**
| Coluna     | Tipo        | Restrições                            |
|------------|-------------|----------------------------------------|
| batch_id   | TEXT        | PK, DEFAULT `gen_random_uuid()`        |
| file_name  | TEXT        | NOT NULL                               |
| status     | TEXT        | NOT NULL DEFAULT `open`                |
| created_at | TIMESTAMPTZ | NOT NULL DEFAULT `now()`               |
| closed_at  | TIMESTAMPTZ |                                        |

**records**
| Coluna   | Tipo   | Restrições                                                |
|----------|--------|------------------------------------------------------------|
| batch_id | TEXT   | NOT NULL, FK → bronze.batches(batch_id) ON DELETE CASCADE |
| seq_no   | BIGINT | NOT NULL                                                   |
| raw_line | TEXT   | NOT NULL                                                   |
| PK       | —      | PRIMARY KEY (batch_id, seq_no)                             |

### Silver

**batches**
| Coluna          | Tipo        | Restrições                                    |
|-----------------|-------------|------------------------------------------------|
| silver_batch_id | TEXT        | PK                                             |
| bronze_batch_id | TEXT        | UNIQUE NOT NULL, FK → bronze.batches(batch_id)|
| status          | TEXT        | NOT NULL DEFAULT `open`                        |
| created_at      | TIMESTAMPTZ | NOT NULL DEFAULT `now()`                       |
| closed_at       | TIMESTAMPTZ |                                                |

**records**
| Coluna         | Tipo          | Restrições                                                    |
|----------------|---------------|----------------------------------------------------------------|
| emitente       | TEXT          | NOT NULL (higienizado)                                        |
| documento      | TEXT          | (alfa-numérico, higienizado)                                  |
| contrato       | TEXT          | (alfa-numérico, higienizado)                                  |
| categoria      | TEXT          | Normalizado (sinônimos + Levenshtein)                         |
| qtdnota        | BIGINT        |                                                                |
| fatura         | TEXT          | (alfa-numérico, higienizado)                                  |
| valor          | NUMERIC(15,2) | Suporte locale pt-BR                                          |
| data_compra    | DATE          |                                                                |
| data_pagamento | DATE          |                                                                |
| created_at     | TIMESTAMPTZ   | DEFAULT `now()`                                               |
| updated_at     | TIMESTAMPTZ   | DEFAULT `now()`                                               |
| PK             | —             | PRIMARY KEY (emitente, documento, contrato, fatura)           |

**records_snapshot**
| Coluna          | Tipo          | Restrições |
|-----------------|---------------|-------------|
| silver_batch_id | TEXT          | NOT NULL    |
| seq_no          | BIGINT        | NOT NULL    |
| emitente        | TEXT          | NOT NULL    |
| documento       | TEXT          |             |
| contrato        | TEXT          |             |
| categoria       | TEXT          |             |
| qtdnota         | BIGINT        |             |
| fatura          | TEXT          |             |
| valor           | NUMERIC(15,2) |             |
| data_compra     | DATE          |             |
| data_pagamento  | DATE          |             |
| created_at      | TIMESTAMPTZ   | DEFAULT `now()` |
| PK              | —             | PRIMARY KEY (silver_batch_id, seq_no, emitente, documento, contrato, fatura) |

### Gold

**records**
| Coluna       | Tipo        | Restrições                      |
|--------------|-------------|----------------------------------|
| business_key | TEXT        | PK                               |
| data         | JSONB       | NOT NULL                         |
| version      | BIGINT      | NOT NULL DEFAULT 1               |
| updated_at   | TIMESTAMPTZ | NOT NULL DEFAULT `now()`         |

### DLQ

**records**
| Coluna     | Tipo        | Restrições                 |
|------------|-------------|-----------------------------|
| id         | BIGSERIAL   | PK                          |
| stage      | TEXT        | NOT NULL                    |
| batch_id   | TEXT        |                             |
| seq_no     | BIGINT      |                             |
| payload    | TEXT        |                             |
| error      | TEXT        |                             |
| attempts   | INT         | NOT NULL DEFAULT 0          |
| created_at | TIMESTAMPTZ | NOT NULL DEFAULT `now()`    |

---

## ⚙️ Configuração de Schema (YAML)

- Define campos, tipos, formatos de data e locale (ex.: `pt-BR`)  
- Arquivo exemplo: [`schema/sample_ptbr.yaml`](schema/sample_ptbr.yaml)  
- `business_key` define a chave de negócio usada para idempotência/publicação  

---

## 🐳 Como Rodar e Testar

1. Adicione o arquivo `base_ficticia_dados_prova.txt` no diretório `data/`.

2. Suba os serviços:
   ```bash
   docker compose --profile app up --build
   ```

3. Acompanhe os logs:
   ```bash
   docker compose logs -f migrator ingest silver
   # ou
   tail -f logs/*.log
   ```

---

## 🔄 Integração Contínua (CI)

- **Build + testes** automáticos a cada push/PR  
- Validação de qualidade de código com checagens automatizadas  
- Garante que migrações e ingestão só sobem se o *migrator* rodar com sucesso  

---

## 📌 Dicas

- Ajuste `.env` para configurar logs, banco e batches  
- CSV autodetecta separadores (`; , 	 |`)  
- Logs são gravados em `logs/*.log`  

---
