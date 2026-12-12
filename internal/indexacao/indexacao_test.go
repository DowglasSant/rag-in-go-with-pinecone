package indexacao

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"rag-pinecone/internal/rag"
)

type embeddingsTeste struct {
	textos []string
}

func (e *embeddingsTeste) EmbeddingDocumento(_ context.Context, texto string) ([]float32, error) {
	e.textos = append(e.textos, texto)
	return []float32{1}, nil
}

type repositorioTeste struct {
	textos  map[string][]string
	remover []string
	chunks  []rag.Chunk
}

func (r *repositorioTeste) ListarTextos(context.Context) (map[string][]string, error) {
	return r.textos, nil
}

func (r *repositorioTeste) AplicarAlteracoes(_ context.Context, _ map[string][]string, remover []string, chunks []rag.Chunk) error {
	r.remover, r.chunks = remover, chunks
	return nil
}

func TestIndexacaoIncremental(t *testing.T) {
	pasta := t.TempDir()
	for nome, texto := range map[string]string{
		"igual.txt": "Texto   igual.",
		"mudou.md":  "Texto atualizado.",
		"novo.txt":  "Novo documento.",
		"vazio.txt": "  ",
	} {
		if err := os.WriteFile(filepath.Join(pasta, nome), []byte(texto), 0600); err != nil {
			t.Fatal(err)
		}
	}

	embeddings := &embeddingsTeste{}
	repositorio := &repositorioTeste{textos: map[string][]string{
		"igual.txt": {"Texto igual."},
		"mudou.md":  {"Texto antigo."},
		"saiu.txt":  {"Documento removido."},
		"vazio.txt": {"Documento esvaziado."},
	}}
	total, err := Novo(embeddings, repositorio).Indexar(context.Background(), pasta)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || !slices.Equal(embeddings.textos, []string{"Texto atualizado.", "Novo documento."}) {
		t.Fatalf("total = %d, textos enviados = %v", total, embeddings.textos)
	}
	slices.Sort(repositorio.remover)
	if !slices.Equal(repositorio.remover, []string{"mudou.md", "saiu.txt", "vazio.txt"}) {
		t.Fatalf("arquivos a substituir ou remover: %v", repositorio.remover)
	}
	if len(repositorio.chunks) != 2 || repositorio.chunks[0].Documento != "mudou.md" || repositorio.chunks[1].Documento != "novo.txt" {
		t.Fatalf("chunks a gravar: %v", repositorio.chunks)
	}
}

func TestIndexarApenasDocumentoNovo(t *testing.T) {
	pasta := t.TempDir()
	if err := os.WriteFile(filepath.Join(pasta, "novo.txt"), []byte("Novo documento."), 0600); err != nil {
		t.Fatal(err)
	}

	repositorio := &repositorioTeste{}
	total, err := Novo(&embeddingsTeste{}, repositorio).Indexar(context.Background(), pasta)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(repositorio.remover) != 0 || len(repositorio.chunks) != 1 {
		t.Fatalf("total = %d, remoções = %v, chunks gravados = %v", total, repositorio.remover, repositorio.chunks)
	}
}

func TestDividirEmChunksLimitaPalavras(t *testing.T) {
	palavras := make([]string, maxPalavras+1)
	for i := range palavras {
		palavras[i] = "pedal"
	}
	chunks := dividirEmChunks(strings.Join(palavras, " "))
	if len(chunks) != 2 {
		t.Fatalf("esperados 2 chunks, obtidos %d: %v", len(chunks), chunks)
	}
	for _, chunk := range chunks {
		if quantidade := len(strings.Fields(chunk)); quantidade > maxPalavras {
			t.Fatalf("chunk excedeu o limite de palavras (%d): %q", quantidade, chunk)
		}
	}
}
