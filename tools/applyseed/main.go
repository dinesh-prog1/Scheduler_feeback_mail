package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
)

func main() {
	envPath := flag.String("env", ".env", "path to .env file")
	sqlPath := flag.String("sql", "db/seed_admin.sql", "sql file to execute")
	timeout := flag.Duration("timeout", 15*time.Second, "execution timeout")
	flag.Parse()

	if err := godotenv.Load(*envPath); err != nil {
		log.Printf("warning: could not load env file %s: %v", *envPath, err)
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL not set in environment or .env")
	}

	b, err := ioutil.ReadFile(*sqlPath)
	if err != nil {
		log.Fatalf("failed to read sql file %s: %v", *sqlPath, err)
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	if _, err := db.ExecContext(ctx, string(b)); err != nil {
		log.Fatalf("failed to execute seed: %v", err)
	}

	fmt.Println("Seed applied successfully")
}
