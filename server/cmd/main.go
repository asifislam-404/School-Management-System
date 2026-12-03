package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"school/internal/config"
	"school/internal/db"
	"school/internal/handlers"
	"school/internal/middleware"
	"school/internal/models"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	conn, err := db.Open(ctx, cfg)
	cancel()
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	api := handlers.API{DB: conn, JWTSecret: []byte(cfg.JWTSecret)}
	mux := http.NewServeMux()
	protect := func(handler http.HandlerFunc, roles ...string) http.Handler {
		return middleware.Authenticate(api.JWTSecret, middleware.RequireRoles(roles...)(handler))
	}
	mux.HandleFunc("POST /api/auth/login", api.Login)
	mux.Handle("GET /api/auth/me", protect(api.Me, models.SuperAdmin, models.Admin, models.Teacher, models.Student))
	mux.Handle("POST /api/admin/sub-admins", protect(api.CreateAdmin, models.SuperAdmin))
	mux.Handle("GET /api/admin/users", protect(api.ListUsers, models.SuperAdmin, models.Admin))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		middleware.Write(w, http.StatusNotFound, nil, "API route not found")
	})
	mux.Handle("/", http.FileServer(http.Dir("../client")))

	server := &http.Server{
		Addr: ":" + cfg.Port, Handler: middleware.CORS(cfg.ClientOrigin, mux),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("Listening on http://localhost:%s", cfg.Port)
	log.Fatal(server.ListenAndServe())
}
