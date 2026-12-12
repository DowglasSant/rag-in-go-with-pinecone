package indexacao

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"rag-pinecone/internal/rag"
)

type GeradorEmbeddings interface {
	EmbeddingDocumento(ctx context.Context, texto string) ([]float32, error)
}

type Repositorio interface {
	ListarTextos(ctx context.Context) (map[string][]string, error)
	AplicarAlteracoes(ctx context.Context, anterior map[string][]string, remover []string, chunks []rag.Chunk) error
}

type Indexador struct {
	embeddings  GeradorEmbeddings
	repositorio Repositorio
}

type alteracoesIndice struct {
	chunks                            []rag.Chunk
	remover                           []string
	alterados, inalterados, excluidos int
}

func Novo(embeddings GeradorEmbeddings, repositorio Repositorio) *Indexador {
	return &Indexador{embeddings: embeddings, repositorio: repositorio}
}

func (i *Indexador) Indexar(ctx context.Context, diretorio string) (int, error) {
	inicio := time.Now()
	slog.InfoContext(ctx, "indexação iniciada")

	arquivos, err := os.ReadDir(diretorio)
	if err != nil {
		return 0, err
	}

	anterior, err := i.repositorio.ListarTextos(ctx)
	if err != nil {
		return 0, fmt.Errorf("ler índice: %w", err)
	}

	alteracoes, err := i.prepararAlteracoes(ctx, diretorio, arquivos, anterior)
	if err != nil {
		return 0, err
	}

	if len(alteracoes.remover) > 0 || len(alteracoes.chunks) > 0 {
		slog.InfoContext(ctx, "gravando alterações no índice",
			"documentos_alterados", alteracoes.alterados,
			"documentos_excluidos", alteracoes.excluidos)

		if err := i.repositorio.AplicarAlteracoes(ctx, anterior, alteracoes.remover, alteracoes.chunks); err != nil {
			return 0, fmt.Errorf("salvar índice: %w", err)
		}
	}

	slog.InfoContext(ctx, "indexação concluída",
		"documentos_alterados", alteracoes.alterados,
		"documentos_inalterados", alteracoes.inalterados,
		"documentos_excluidos", alteracoes.excluidos,
		"chunks_indexados", len(alteracoes.chunks),
		"duracao_ms", time.Since(inicio).Milliseconds())

	return len(alteracoes.chunks), nil
}

func (i *Indexador) prepararAlteracoes(
	ctx context.Context,
	diretorio string,
	arquivos []os.DirEntry,
	anterior map[string][]string,
) (alteracoesIndice, error) {
	presentes := make(map[string]bool)
	var alteracoes alteracoesIndice

	for _, arquivo := range arquivos {
		nome := arquivo.Name()
		extensao := filepath.Ext(nome)
		if !arquivo.Type().IsRegular() || (extensao != ".txt" && extensao != ".md") {
			continue
		}

		conteudo, err := os.ReadFile(filepath.Join(diretorio, nome))
		if err != nil {
			return alteracoesIndice{}, err
		}

		trechos := dividirEmChunks(string(conteudo))
		if len(trechos) == 0 {
			continue
		}

		presentes[nome] = true
		trechosAnteriores, jaIndexado := anterior[nome]
		if slices.Equal(trechosAnteriores, trechos) {
			alteracoes.inalterados++
			continue
		}

		alteracoes.alterados++
		if jaIndexado {
			alteracoes.remover = append(alteracoes.remover, nome)
		}

		chunks, err := i.gerarChunks(ctx, nome, trechos)
		if err != nil {
			return alteracoesIndice{}, err
		}

		alteracoes.chunks = append(alteracoes.chunks, chunks...)
	}

	for nome := range anterior {
		if !presentes[nome] {
			alteracoes.remover = append(alteracoes.remover, nome)
			alteracoes.excluidos++
		}
	}

	return alteracoes, nil
}

func (i *Indexador) gerarChunks(ctx context.Context, nome string, trechos []string) ([]rag.Chunk, error) {
	slog.InfoContext(ctx, "gerando embeddings do documento", "arquivo", nome, "chunks", len(trechos))
	chunks := make([]rag.Chunk, 0, len(trechos))

	for posicao, texto := range trechos {
		vetor, err := i.embeddings.EmbeddingDocumento(ctx, texto)
		if err != nil {
			return nil, fmt.Errorf("%s, chunk %d: %w", nome, posicao+1, err)
		}

		chunks = append(chunks, rag.Chunk{
			Documento: nome,
			Posicao:   posicao + 1,
			Texto:     texto,
			Vetor:     vetor,
		})
	}

	return chunks, nil
}
