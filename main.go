package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"school/backend/internal/handlers"
	"school/backend/internal/middleware"
	"school/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	conn, err := openDatabase(ctx, cfg)
	cancel()
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	api := handlers.API{DB: conn, JWTSecret: []byte(cfg.JWTSecret)}

	server := &http.Server{
		Addr: ":" + cfg.Port, Handler: middleware.CORS(cfg.ClientOrigin, newRouter(api)),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second,
		WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("Listening on http://localhost:%s", cfg.Port)
	log.Fatal(server.ListenAndServe())
}
