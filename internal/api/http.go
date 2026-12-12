package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

func postJSON[T any](
	ctx context.Context,
	client *http.Client,
	url string,
	payload any,
	headers map[string]string,
) (T, error) {
	var resultado T

	body, err := json.Marshal(payload)
	if err != nil {
		return resultado, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return resultado, err
	}

	req.Header.Set("Content-Type", "application/json")
	for chave, valor := range headers {
		req.Header.Set(chave, valor)
	}

	resp, err := client.Do(req)
	if err != nil {
		return resultado, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return resultado, fmt.Errorf("erro HTTP %d: %s", resp.StatusCode, body)
	}

	if err := json.NewDecoder(resp.Body).Decode(&resultado); err != nil {
		return resultado, err
	}

	return resultado, nil
}
