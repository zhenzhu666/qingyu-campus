package main

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"jobportal/internal/config"
	"jobportal/web/internal/httpapi"
	"log"
	"net/http"
	"time"
)

func main() {
	conn, err := grpc.NewClient(config.Env("LOGIC_ADDR", "127.0.0.1:50051"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	server := http.Server{Addr: config.Env("WEB_ADDR", "127.0.0.1:8080"), Handler: httpapi.New(conn, []byte(config.Secret("jwt"))), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("web listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
