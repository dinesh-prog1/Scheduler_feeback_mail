package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"time"

	"schedulaer_employee/app"
	"schedulaer_employee/config"
	"schedulaer_employee/router"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	cfg := config.Load()

	db, err := sql.Open("pgx", cfg.DBUrl)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	defer db.Close()

	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	application := app.New(cfg, db)

	ctx := context.Background()
	if err := application.Start(ctx); err != nil {
		log.Fatalf("start app: %v", err)
	}

	// API router (returns http.Handler)
	apiHandler := router.New(application.Handler, application.AuthService)

	// ROOT mux
	rootMux := http.NewServeMux()

	// Mount API
	rootMux.Handle("/", apiHandler)

	// Mount static files
	rootMux.Handle(
		"/public/",
		http.StripPrefix(
			"/public/",
			http.FileServer(http.Dir("./public")),
		),
	)

	//Server
	srv := &http.Server{
		Addr:    ":" + cfg.HTTPPort,
		Handler: rootMux,
	}

	log.Printf("starting HTTP server on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
