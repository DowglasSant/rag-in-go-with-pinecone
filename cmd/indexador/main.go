package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"rag-pinecone/internal/api"
	"rag-pinecone/internal/config"
	"rag-pinecone/internal/indexacao"
	"rag-pinecone/internal/pinecone"
)

func main() {
	diretorio := flag.String("docs", "documentos", "diretório dos arquivos .txt e .md")
	flag.Parse()

	if err := executar(context.Background(), *diretorio); err != nil {
		log.Fatal(err)
	}
}

func executar(ctx context.Context, diretorio string) error {
	if err := config.CarregarEnv(); err != nil {
		return err
	}

	chaveVoyage := os.Getenv("VOYAGE_API_KEY")
	if chaveVoyage == "" {
		return fmt.Errorf("defina VOYAGE_API_KEY")
	}

	repositorio, err := pinecone.Abrir(
		os.Getenv("PINECONE_API_KEY"),
		os.Getenv("PINECONE_INDEX_HOST"),
		os.Getenv("PINECONE_NAMESPACE"),
		os.Getenv("PINECONE_VECTOR_FIELD"),
	)
	if err != nil {
		return err
	}
	defer repositorio.Close()

	httpClient := &http.Client{Timeout: 60 * time.Second}
	indexador := indexacao.Novo(api.NovoVoyage(httpClient, chaveVoyage), repositorio)
	total, err := indexador.Indexar(ctx, diretorio)
	if err != nil {
		return err
	}

	fmt.Printf("%d chunks indexados.\n", total)
	return nil
}
