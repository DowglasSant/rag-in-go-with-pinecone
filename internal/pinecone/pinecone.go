package pinecone

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"sort"

	"rag-pinecone/internal/rag"

	pc "github.com/pinecone-io/go-pinecone/v7/pinecone"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	idPrefix           = "rag#"
	maxBatchSize       = 1000
	maxUpsertBatchSize = 100
)

type Repositorio struct {
	index *pc.IndexConnection
}

func Abrir(apiKey, host, namespace string) (*Repositorio, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("defina PINECONE_API_KEY")
	}

	if host == "" {
		return nil, fmt.Errorf("defina PINECONE_INDEX_HOST")
	}

	client, err := pc.NewClient(pc.NewClientParams{ApiKey: apiKey})
	if err != nil {
		return nil, fmt.Errorf("conectar ao Pinecone: %w", err)
	}

	index, err := client.Index(pc.NewIndexConnParams{Host: host, Namespace: namespace})
	if err != nil {
		return nil, fmt.Errorf("conectar ao índice Pinecone: %w", err)
	}

	return &Repositorio{index: index}, nil
}

func (r *Repositorio) Close() error {
	return r.index.Close()
}

func (r *Repositorio) ListarTextos(ctx context.Context) (map[string][]string, error) {
	textosPorPosicao := make(map[string]map[int]string)
	prefix := idPrefix
	var token *string

	for {
		pagina, err := r.index.ListVectors(ctx, &pc.ListVectorsRequest{
			Prefix:          &prefix,
			PaginationToken: token,
		})

		if err != nil {
			return nil, fmt.Errorf("listar vetores no Pinecone: %w", err)
		}

		ids := make([]string, 0, len(pagina.VectorIds))
		for _, id := range pagina.VectorIds {
			if id == nil {
				return nil, fmt.Errorf("Pinecone retornou um ID de vetor vazio")
			}

			ids = append(ids, *id)
		}

		for inicio := 0; inicio < len(ids); inicio += maxBatchSize {
			fim := min(inicio+maxBatchSize, len(ids))
			registros, err := r.index.FetchVectors(ctx, ids[inicio:fim])
			if err != nil {
				return nil, fmt.Errorf("ler vetores no Pinecone: %w", err)
			}

			for _, id := range ids[inicio:fim] {
				registro, ok := registros.Vectors[id]
				if !ok || registro.Metadata == nil {
					return nil, fmt.Errorf("metadados ausentes para o vetor %q", id)
				}

				campos := registro.Metadata.AsMap()
				documento, ok := campos["document"].(string)
				if !ok || documento == "" {
					return nil, fmt.Errorf("nome de documento inválido nos metadados do vetor %q", id)
				}

				texto, ok := campos["text"].(string)
				if !ok {
					return nil, fmt.Errorf("texto ausente nos metadados do vetor %q", id)
				}

				posicaoFloat, ok := campos["position"].(float64)
				if !ok || posicaoFloat < 1 || posicaoFloat > math.MaxInt || math.Trunc(posicaoFloat) != posicaoFloat {
					return nil, fmt.Errorf("posição inválida nos metadados do vetor %q", id)
				}

				posicao := int(posicaoFloat)
				if id != vectorID(documento, posicao) {
					return nil, fmt.Errorf("ID e metadados inconsistentes para o vetor %q", id)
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

		if pagina.NextPaginationToken == nil {
			break
		}

		token = pagina.NextPaginationToken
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
	vetores := make([]*pc.Vector, 0, len(chunks))
	novasPosicoes := make(map[string]int)
	for _, chunk := range chunks {
		metadata, err := structpb.NewStruct(map[string]interface{}{
			"document": chunk.Documento,
			"position": float64(chunk.Posicao),
			"text":     chunk.Texto,
		})

		if err != nil {
			return fmt.Errorf("criar metadados do chunk %q: %w", chunk.Documento, err)
		}

		valores := chunk.Vetor
		vetores = append(vetores, &pc.Vector{
			Id:       vectorID(chunk.Documento, chunk.Posicao),
			Values:   &valores,
			Metadata: metadata,
		})

		if chunk.Posicao > novasPosicoes[chunk.Documento] {
			novasPosicoes[chunk.Documento] = chunk.Posicao
		}
	}

	for inicio := 0; inicio < len(vetores); inicio += maxUpsertBatchSize {
		fim := min(inicio+maxUpsertBatchSize, len(vetores))
		if _, err := r.index.UpsertVectors(ctx, vetores[inicio:fim]); err != nil {
			return fmt.Errorf("gravar vetores no Pinecone: %w", err)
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
		if err := r.index.DeleteVectorsById(ctx, idsParaRemover[inicio:fim]); err != nil {
			return fmt.Errorf("remover vetores antigos do Pinecone: %w", err)
		}
	}

	return nil
}

func (r *Repositorio) Buscar(ctx context.Context, embedding []float32, topK int) ([]rag.Resultado, error) {
	resposta, err := r.index.QueryByVectorValues(ctx, &pc.QueryByVectorValuesRequest{
		Vector:          embedding,
		TopK:            uint32(topK),
		IncludeMetadata: true,
	})
	if err != nil {
		return nil, fmt.Errorf("consultar Pinecone: %w", err)
	}

	resultados := make([]rag.Resultado, 0, len(resposta.Matches))
	for _, match := range resposta.Matches {
		if match.Vector == nil || match.Vector.Metadata == nil {
			return nil, fmt.Errorf("Pinecone retornou um resultado sem metadados")
		}

		campos := match.Vector.Metadata.AsMap()
		documento, docOK := campos["document"].(string)
		texto, textoOK := campos["text"].(string)
		posicao, posOK := campos["position"].(float64)

		if !docOK || !textoOK || !posOK || posicao < 1 || posicao > math.MaxInt || math.Trunc(posicao) != posicao {
			return nil, fmt.Errorf("Pinecone retornou metadados inválidos para o vetor %q", match.Vector.Id)
		}

		resultados = append(resultados, rag.Resultado{
			Documento:    documento,
			Posicao:      int(posicao),
			Texto:        texto,
			Similaridade: float64(match.Score),
		})
	}

	return resultados, nil
}

func vectorID(documento string, posicao int) string {
	return fmt.Sprintf("%s%s#%06d", idPrefix, base64.RawURLEncoding.EncodeToString([]byte(documento)), posicao)
}
