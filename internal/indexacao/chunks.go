package indexacao

import "strings"

const maxPalavras = 15

func dividirEmChunks(texto string) []string {
	texto = strings.ReplaceAll(texto, "\r\n", "\n")
	texto = strings.ReplaceAll(texto, "\r", "\n")
	var chunks []string
	var atual []string

	for paragrafo := range strings.SplitSeq(texto, "\n\n") {
		palavras := strings.Fields(paragrafo)
		if len(palavras) == 0 {
			continue
		}

		if len(atual) > 0 && len(atual)+len(palavras) > maxPalavras {
			chunks = append(chunks, strings.Join(atual, " "))
			atual = nil
		}

		for len(palavras) >= maxPalavras {
			chunks = append(chunks, strings.Join(palavras[:maxPalavras], " "))
			palavras = palavras[maxPalavras:]
		}
		atual = append(atual, palavras...)
	}

	if len(atual) > 0 {
		chunks = append(chunks, strings.Join(atual, " "))
	}

	return chunks
}
