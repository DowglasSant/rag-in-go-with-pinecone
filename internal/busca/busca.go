package busca

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"rag-pinecone/internal/rag"
)

type GeradorEmbeddings interface {
	EmbeddingConsulta(ctx context.Context, texto string) ([]float32, error)
}

type Repositorio interface {
	Buscar(ctx context.Context, embedding []float32, topK int) ([]rag.Resultado, error)
}

type GeradorResposta interface {
	Responder(ctx context.Context, pergunta string, contexto []string) (string, error)
}

type Busca struct {
	embeddings  GeradorEmbeddings
	repositorio Repositorio
	gerador     GeradorResposta
}

func Nova(embeddings GeradorEmbeddings, repositorio Repositorio, gerador GeradorResposta) *Busca {
	return &Busca{embeddings: embeddings, repositorio: repositorio, gerador: gerador}
}

func (b *Busca) Responder(ctx context.Context, pergunta string, topK int, debug io.Writer) (string, error) {
	inicio := time.Now()
	slog.InfoContext(ctx, "busca iniciada", "top_k", topK)

	vetor, err := b.embeddings.EmbeddingConsulta(ctx, pergunta)
	if err != nil {
		return "", err
	}

	slog.InfoContext(ctx, "consultando índice")

	resultados, err := b.repositorio.Buscar(ctx, vetor, topK)
	if err != nil {
		return "", fmt.Errorf("buscar chunks: %w", err)
	}

	if len(resultados) == 0 {
		slog.InfoContext(ctx, "busca concluída sem chunks", "duracao_ms", time.Since(inicio).Milliseconds())
		return "Não sei.", nil
	}

	chunks := make([]string, 0, len(resultados))
	for _, resultado := range resultados {
		chunks = append(chunks, resultado.Texto)
		if debug != nil {
			if _, err := fmt.Fprintf(debug, "%s, chunk %d, similaridade %.3f\n%s\n\n",
				resultado.Documento, resultado.Posicao, resultado.Similaridade, resultado.Texto); err != nil {
				return "", fmt.Errorf("escrever resultados de depuração: %w", err)
			}
		}
	}

	slog.InfoContext(ctx, "gerando resposta", "chunks", len(chunks))

	resposta, err := b.gerador.Responder(ctx, pergunta, chunks)
	if err != nil {
		return "", err
	}

	slog.InfoContext(ctx, "busca concluída",
		"chunks", len(chunks), "duracao_ms", time.Since(inicio).Milliseconds())

	return resposta, nil
}
