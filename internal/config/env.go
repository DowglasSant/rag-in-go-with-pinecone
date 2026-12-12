package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

func CarregarEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("não foi possível carregar o .env, confira o formato e as permissões do arquivo")
}
