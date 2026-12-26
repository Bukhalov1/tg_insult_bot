package main

import (
	"github.com/joho/godotenv"
	"os"
	"strings"
)

func credentials() (string, string, error) {
	if err := godotenv.Load(".env"); err != nil {
		return "", "", err
	}
	return strings.TrimSpace(os.Getenv("TOKEN")), strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")), nil
}
