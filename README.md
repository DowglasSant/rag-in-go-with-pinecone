# RAG para oficina de bicicletas

Exemplo de **Retrieval-Augmented Generation (RAG)** em Go para responder dúvidas sobre a oficina fictícia Pedal Livre. O indexador transforma os documentos da oficina em vetores no Pinecone. A busca recupera os trechos mais relevantes e os envia ao Claude como contexto.

## Como funciona

```mermaid
flowchart LR
    subgraph I["1. Indexação"]
        D["Documentos .txt e .md"] --> C["Divisão em chunks"]
        C --> V["Voyage · embeddings dos documentos"]
    end
    V --> P[("Pinecone · índice de documentos")]
    subgraph B["2. Busca e resposta"]
        Q["Pergunta"] --> E["Voyage · embedding da pergunta"]
        E --> R["Recuperação por similaridade de cosseno"]
        R --> L["Claude · resposta com contexto"]
    end
    P --> R
```

O indexador lê arquivos `.txt` e `.md` da pasta configurada e os divide em chunks de até 15 palavras. Ele compara o conteúdo local com os metadados do Pinecone e só gera embeddings para documentos novos ou alterados. Trechos antigos e documentos removidos são excluídos do namespace. A busca cria o embedding da pergunta, recupera os chunks mais próximos e pede ao Claude uma resposta baseada apenas neles.

> A pasta passada ao indexador representa o conjunto completo de documentos daquele namespace.

## Ferramentas

| Ferramenta | Papel |
| --- | --- |
| **Go 1.25+** | Comandos de indexação e busca |
| **Pinecone Go SDK v7** | Armazenamento e recuperação de documentos com vetores |
| **Voyage AI** · `voyage-4` | Embeddings de 1024 dimensões |
| **Anthropic Claude** · `claude-sonnet-5-5` | Geração de respostas |
| **godotenv** | Leitura das variáveis de `.env` |

O índice Pinecone deve ser um **document index** com um campo vetorial denso de **1024 dimensões** e métrica **cosine**. O nome desse campo é configurado em `PINECONE_VECTOR_FIELD`. Os campos `document`, `position` e `text` são enviados como metadados dos documentos e ficam disponíveis para filtros.

## Início rápido

Você precisa de Go 1.25 ou superior, de uma conta Pinecone e de acesso às APIs da Voyage e Anthropic.

### 1. Crie o índice no Pinecone

No console do Pinecone, crie um **document index** com um campo vetorial denso, por exemplo `embedding`, de 1024 dimensões e métrica `cosine`. Copie o host/endereço do índice para a configuração abaixo. Os comandos não criam nem removem o índice.

### 2. Configure as chaves

Na raiz do projeto:

```sh
cp .env.example .env
```

Preencha estas variáveis no `.env`:

| Variável | Uso |
| --- | --- |
| `PINECONE_API_KEY` | Autenticação com o Pinecone |
| `PINECONE_INDEX_HOST` | Host do índice criado no console |
| `PINECONE_NAMESPACE` | Namespace isolado para os vetores (padrão: `oficina`) |
| `PINECONE_VECTOR_FIELD` | Nome do campo vetorial denso definido no schema (padrão sugerido: `embedding`) |
| `VOYAGE_API_KEY` | Embeddings na indexação e na busca |
| `ANTHROPIC_API_KEY` | Respostas na busca |

Variáveis definidas no ambiente têm prioridade sobre o arquivo `.env`.

### 3. Indexe os documentos

```sh
go run ./cmd/indexador
```

Por padrão, o comando lê `documentos/`. Para usar outra pasta:

```sh
go run ./cmd/indexador -docs caminho/da/pasta
```

### 4. Faça uma pergunta

```sh
go run ./cmd/busca -debug "Quanto custa revisar uma bicicleta?"
```

Use `-top 3` para recuperar três trechos. Sem `-debug`, apenas a resposta é enviada a `stdout`; os logs são enviados a `stderr`.

## Estrutura do projeto

| Caminho | Responsabilidade |
| --- | --- |
| `cmd/indexador` | Indexação dos documentos |
| `cmd/busca` | Busca e resposta para uma pergunta |
| `internal/indexacao` | Leitura, chunking e sincronização incremental |
| `internal/busca` | Recuperação de trechos e geração da resposta |
| `internal/api` | Clientes HTTP da Voyage e do Claude |
| `internal/pinecone` | Gravação, listagem e consulta vetorial |
| `internal/config` | Configuração do ambiente |
| `internal/rag` | Tipos compartilhados |
| `documentos` | Conteúdo fictício da oficina Pedal Livre |

## Testes

```sh
go test ./...
go vet ./...
```
