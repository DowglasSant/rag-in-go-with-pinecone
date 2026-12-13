package pinecone

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"sort"

	"rag-pinecone/internal/rag"

	pc "github.com/pinecone-io/go-pinecone/v7/pinecone"
)

const (
	idPrefix           = "rag#"
	maxBatchSize       = 1000
	maxUpsertBatchSize = 100
)

type Repositorio struct {
	index       *pc.IndexConnection
	vectorField string
}

func Abrir(apiKey, host, namespace, vectorField string) (*Repositorio, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("defina PINECONE_API_KEY")
	}
	if host == "" {
		return nil, fmt.Errorf("defina PINECONE_INDEX_HOST")
	}
	if vectorField == "" {
		return nil, fmt.Errorf("defina PINECONE_VECTOR_FIELD")
	}

	client, err := pc.NewClient(pc.NewClientParams{ApiKey: apiKey})
	if err != nil {
		return nil, fmt.Errorf("conectar ao Pinecone: %w", err)
	}

	index, err := client.Index(pc.NewIndexConnParams{Host: host, Namespace: namespace})
	if err != nil {
		return nil, fmt.Errorf("conectar ao índice Pinecone: %w", err)
	}

	return &Repositorio{index: index, vectorField: vectorField}, nil
}

func (r *Repositorio) Close() error {
	return r.index.Close()
}

func (r *Repositorio) ListarTextos(ctx context.Context) (map[string][]string, error) {
	textosPorPosicao := make(map[string]map[int]string)
	prefix := idPrefix
	var token *string

	for {
		pagina, err := r.index.ListDocuments(ctx, &pc.ListDocumentsRequest{
			Prefix:          &prefix,
			PaginationToken: token,
		})

		if err != nil {
			return nil, fmt.Errorf("listar documentos no Pinecone: %w", err)
		}

		ids := make([]string, 0, len(pagina.Documents))
		for _, documento := range pagina.Documents {
			ids = append(ids, documento.Id)
		}

		for inicio := 0; inicio < len(ids); inicio += maxBatchSize {
			fim := min(inicio+maxBatchSize, len(ids))
			registros, err := r.index.FetchDocuments(ctx, &pc.FetchDocumentsRequest{
				Ids:           ids[inicio:fim],
				IncludeFields: []string{"document", "position", "text"},
			})
			if err != nil {
				return nil, fmt.Errorf("ler documentos no Pinecone: %w", err)
			}
			for _, id := range ids[inicio:fim] {
				registro, ok := registros.Documents[id]
				if !ok {
					return nil, fmt.Errorf("documento %q não encontrado no Pinecone", id)
				}

				documento, posicao, texto, err := lerCamposDocumento(id, registro)
				if err != nil {
					return nil, err
				}

				if textosPorPosicao[documento] == nil {
					textosPorPosicao[documento] = make(map[int]string)
				}

				if _, exists := textosPorPosicao[documento][posicao]; exists {
					return nil, fmt.Errorf("posição duplicada no documento %q: %d", documento, posicao)
				}

				textosPorPosicao[documento][posicao] = texto
			}
		}

		if pagina.Pagination == nil || pagina.Pagination.Next == "" {
			break
		}

		token = &pagina.Pagination.Next
	}

	resultado := make(map[string][]string, len(textosPorPosicao))
	for documento, trechos := range textosPorPosicao {
		posicoes := make([]int, 0, len(trechos))
		for posicao := range trechos {
			posicoes = append(posicoes, posicao)
		}

		sort.Ints(posicoes)
		for i, posicao := range posicoes {
			if posicao != i+1 {
				return nil, fmt.Errorf("posições não contíguas no documento %q", documento)
			}
		}

		textos := make([]string, 0, len(posicoes))
		for _, posicao := range posicoes {
			textos = append(textos, trechos[posicao])
		}

		resultado[documento] = textos
	}

	return resultado, nil
}

func (r *Repositorio) AplicarAlteracoes(
	ctx context.Context,
	anterior map[string][]string,
	remover []string,
	chunks []rag.Chunk,
) error {
	documentos := make([]pc.Document, 0, len(chunks))
	novasPosicoes := make(map[string]int)
	for _, chunk := range chunks {
		documentos = append(documentos, pc.Document{
			"_id":         vectorID(chunk.Documento, chunk.Posicao),
			r.vectorField: chunk.Vetor,
			"document":    chunk.Documento,
			"position":    chunk.Posicao,
			"text":        chunk.Texto,
		})

		if chunk.Posicao > novasPosicoes[chunk.Documento] {
			novasPosicoes[chunk.Documento] = chunk.Posicao
		}
	}

	for inicio := 0; inicio < len(documentos); inicio += maxUpsertBatchSize {
		fim := min(inicio+maxUpsertBatchSize, len(documentos))
		resposta, err := r.index.UpsertDocuments(ctx, &pc.UpsertDocumentsRequest{
			Documents: documentos[inicio:fim],
		})

		if err != nil {
			return fmt.Errorf("gravar documentos no Pinecone: %w", err)
		}

		if int(resposta.UpsertedCount) != fim-inicio {
			return fmt.Errorf("Pinecone aceitou %d de %d documentos", resposta.UpsertedCount, fim-inicio)
		}
	}

	var idsParaRemover []string
	documentosVistos := make(map[string]struct{}, len(remover))
	for _, documento := range remover {
		if _, exists := documentosVistos[documento]; exists {
			continue
		}

		documentosVistos[documento] = struct{}{}
		for posicao := novasPosicoes[documento] + 1; posicao <= len(anterior[documento]); posicao++ {
			idsParaRemover = append(idsParaRemover, vectorID(documento, posicao))
		}
	}

	for inicio := 0; inicio < len(idsParaRemover); inicio += maxBatchSize {
		fim := min(inicio+maxBatchSize, len(idsParaRemover))
		if _, err := r.index.DeleteDocuments(ctx, &pc.DeleteDocumentsRequest{
			Ids: idsParaRemover[inicio:fim],
		}); err != nil {
			return fmt.Errorf("remover documentos antigos do Pinecone: %w", err)
		}
	}

	return nil
}

func (r *Repositorio) Buscar(ctx context.Context, embedding []float32, topK int) ([]rag.Resultado, error) {
	resposta, err := r.index.SearchDocuments(ctx, &pc.SearchDocumentsRequest{
		TopK: int32(topK),
		ScoreBy: []pc.DocumentScoringMethod{{
			Type:   "dense_vector",
			Fields: []string{r.vectorField},
			Values: &embedding,
		}},
		IncludeFields: []string{"document", "position", "text"},
	})
	if err != nil {
		return nil, fmt.Errorf("consultar Pinecone: %w", err)
	}

	resultados := make([]rag.Resultado, 0, len(resposta.Matches))
	for _, match := range resposta.Matches {
		if match.Score == nil {
			return nil, fmt.Errorf("Pinecone retornou um resultado sem similaridade")
		}
		documento, posicao, texto, err := lerCamposDocumento(match.Id, pc.Document(match.Fields))
		if err != nil {
			return nil, err
		}

		resultados = append(resultados, rag.Resultado{
			Documento:    documento,
			Posicao:      posicao,
			Texto:        texto,
			Similaridade: float64(*match.Score),
		})
	}

	return resultados, nil
}

func lerCamposDocumento(id string, campos pc.Document) (string, int, string, error) {
	documento, docOK := campos["document"].(string)
	texto, textoOK := campos["text"].(string)
	posicao, posOK := campos["position"].(float64)

	if !docOK || documento == "" || !textoOK || !posOK ||
		posicao < 1 || posicao > math.MaxInt || math.Trunc(posicao) != posicao {
		return "", 0, "", fmt.Errorf("metadados inválidos para o documento %q", id)
	}

	posicaoInt := int(posicao)
	if id != vectorID(documento, posicaoInt) {
		return "", 0, "", fmt.Errorf("ID e metadados inconsistentes para o documento %q", id)
	}

	return documento, posicaoInt, texto, nil
}

func vectorID(documento string, posicao int) string {
	return fmt.Sprintf("%s%s#%06d", idPrefix, base64.RawURLEncoding.EncodeToString([]byte(documento)), posicao)
}
