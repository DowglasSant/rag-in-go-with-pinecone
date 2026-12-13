package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"rag-pinecone/internal/api"
	"rag-pinecone/internal/busca"
	"rag-pinecone/internal/config"
	"rag-pinecone/internal/pinecone"
)

func main() {
	topK := flag.Int("top", 2, "quantidade de chunks recuperados")
	debug := flag.Bool("debug", false, "mostrar os chunks recuperados")
	flag.Parse()

	pergunta := strings.TrimSpace(strings.Join(flag.Args(), " "))
	if pergunta == "" || *topK < 1 {
		log.Fatal("informe uma pergunta e use -top com valor maior que zero")
	}

	var saidaDebug io.Writer
	if *debug {
		saidaDebug = os.Stdout
	}

	if err := executar(context.Background(), pergunta, *topK, saidaDebug); err != nil {
		log.Fatal(err)
	}
}

func executar(ctx context.Context, pergunta string, topK int, debug io.Writer) error {
	if err := config.CarregarEnv(); err != nil {
		return err
	}

	chaveVoyage := os.Getenv("VOYAGE_API_KEY")
	chaveClaude := os.Getenv("ANTHROPIC_API_KEY")
	if chaveVoyage == "" || chaveClaude == "" {
		return fmt.Errorf("defina VOYAGE_API_KEY e ANTHROPIC_API_KEY")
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
	servico := busca.Nova(
		api.NovoVoyage(httpClient, chaveVoyage),
		repositorio,
		api.NovoClaude(httpClient, chaveClaude),
	)
	resposta, err := servico.Responder(ctx, pergunta, topK, debug)
	if err != nil {
		return err
	}

	fmt.Println(resposta)
	return nil
}
