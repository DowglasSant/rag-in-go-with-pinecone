package api

import (
	"context"
	"fmt"
	"net/http"
)

const modeloEmbedding = "voyage-4"

type embeddingRequest struct {
	Input     []string `json:"input"`
	Model     string   `json:"model"`
	InputType string   `json:"input_type"`
}

type embeddingResponse struct {
	Data []embeddingResponseData `json:"data"`
}

type embeddingResponseData struct {
	Embedding []float32 `json:"embedding"`
}

type Voyage struct {
	client *http.Client
	chave  string
}

func NovoVoyage(client *http.Client, chave string) *Voyage {
	return &Voyage{client: client, chave: chave}
}

func (v *Voyage) EmbeddingDocumento(ctx context.Context, texto string) ([]float32, error) {
	return v.embedding(ctx, texto, "document")
}

func (v *Voyage) EmbeddingConsulta(ctx context.Context, texto string) ([]float32, error) {
	return v.embedding(ctx, texto, "query")
}

func (v *Voyage) embedding(ctx context.Context, texto, inputType string) ([]float32, error) {
	payload := embeddingRequest{
		Input:     []string{texto},
		Model:     modeloEmbedding,
		InputType: inputType,
	}

	resposta, err := postJSON[embeddingResponse](
		ctx,
		v.client,
		"https://api.voyageai.com/v1/embeddings",
		payload,
		map[string]string{"Authorization": "Bearer " + v.chave},
	)

	if err != nil {
		return nil, fmt.Errorf("Voyage: %w", err)
	}

	if len(resposta.Data) != 1 || len(resposta.Data[0].Embedding) != 1024 {
		return nil, fmt.Errorf("Voyage retornou um embedding inválido, esperado um vetor de 1024 dimensões")
	}

	return resposta.Data[0].Embedding, nil
}
