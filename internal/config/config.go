package config

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

func Env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
func Secret(name string) string {
	b, err := os.ReadFile(filepath.Join(Env("SECRET_DIR", ".secrets/dev"), name))
	v := strings.TrimSpace(string(b))
	if err != nil || len(v) < 32 {
		log.Fatalf("missing or invalid %s file", name)
	}
	return v
}
