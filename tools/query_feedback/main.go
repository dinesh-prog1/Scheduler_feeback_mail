package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL not set in environment or .env")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	id := 173
	if len(os.Args) > 1 {
		fmt.Sscanf(os.Args[1], "%d", &id)
	}

	fmt.Printf("Checking feedback_requests for id=%d\n", id)
	var count int
	err = db.QueryRow("SELECT count(*) FROM feedback_requests WHERE id=$1", id).Scan(&count)
	if err != nil {
		log.Fatalf("query id count: %v", err)
	}
	fmt.Printf("count for id %d = %d\n", id, count)

	fmt.Println("Recent feedback_requests (last 20):")
	rows, err := db.Query(`SELECT id, company_id, feedback_type, scheduled_at, mail_sent, mail_sent_at, response_received, rating, response_text, response_at, service_name
	FROM feedback_requests ORDER BY id DESC LIMIT 20`)
	if err != nil {
		log.Fatalf("query recent: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id2, companyID int
		var ft string
		var scheduledAt sql.NullTime
		var mailSent bool
		var mailSentAt sql.NullTime
		var responseReceived bool
		var rating sql.NullInt32
		var responseText sql.NullString
		var responseAt sql.NullTime
		var serviceName sql.NullString
		if err := rows.Scan(&id2, &companyID, &ft, &scheduledAt, &mailSent, &mailSentAt, &responseReceived, &rating, &responseText, &responseAt, &serviceName); err != nil {
			log.Fatalf("scan: %v", err)
		}
		fmt.Printf("id=%d company=%d type=%s service=%s scheduled=%v mail_sent=%v response_received=%v rating=%v response_at=%v response_text=%v\n",
			id2, companyID, ft, serviceName.String, scheduledAt, mailSent, responseReceived, rating, responseAt, responseText)
	}
	if err := rows.Err(); err != nil {
		log.Fatalf("rows err: %v", err)
	}
}
