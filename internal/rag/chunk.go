package rag

type Chunk struct {
	Documento string
	Posicao   int
	Texto     string
	Vetor     []float32
}

type Resultado struct {
	Documento    string
	Posicao      int
	Texto        string
	Similaridade float64
}
