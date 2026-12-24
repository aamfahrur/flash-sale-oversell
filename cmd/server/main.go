package main

import (
	"cmp"
	"context"
	"log"
	"net/http"
	"os"

	"flash-sale-oversell/internal/api"
	"flash-sale-oversell/internal/store"
)

func main() {
	url := cmp.Or(os.Getenv("DATABASE_URL"), "postgres://demo:demo@127.0.0.1:5433/flashsale")
	addr := cmp.Or(os.Getenv("ADDR"), "127.0.0.1:8080")

	s, err := store.Open(context.Background(), url)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer s.Close()

	log.Printf("server listening on http://%s", addr)
	log.Print(http.ListenAndServe(addr, api.New(s)))
}
