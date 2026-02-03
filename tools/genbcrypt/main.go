package main

import (
	"flag"
	"fmt"
	"log"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	pw := flag.String("password", "ChangeMe123!", "password to hash")
	cost := flag.Int("cost", bcrypt.DefaultCost, "bcrypt cost")
	flag.Parse()

	hash, err := bcrypt.GenerateFromPassword([]byte(*pw), *cost)
	if err != nil {
		log.Fatalf("hash error: %v", err)
	}

	fmt.Println(string(hash))
}
