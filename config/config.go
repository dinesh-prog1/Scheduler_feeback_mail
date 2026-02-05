package config

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
)

// Config holds environment configuration
type Config struct {
	DBUrl     string
	SMTPHost  string
	SMTPPort  string
	SMTPUser  string
	SMTPPass  string
	HTTPPort  string
	FromEmail string
	JWTSecret string
	BaseURL   string
	Timezone  string // IANA timezone (e.g., "Asia/Kolkata" for IST)
}

// Load reads configuration from environment variables (optionally from .env)
func Load() *Config {
	// Load .env from current working directory and parent directories
	if err := godotenv.Load(); err != nil {
		log.Printf("warning: could not load .env file: %v", err)
	}

	c := &Config{
		DBUrl:     os.Getenv("DATABASE_URL"),
		SMTPHost:  os.Getenv("SMTP_HOST"),
		SMTPPort:  os.Getenv("SMTP_PORT"),
		SMTPUser:  os.Getenv("SMTP_USER"),
		SMTPPass:  os.Getenv("SMTP_PASS"),
		HTTPPort:  os.Getenv("HTTP_PORT"),
		FromEmail: os.Getenv("FROM_EMAIL"),
		JWTSecret: os.Getenv("JWT_SECRET"),
		BaseURL:   os.Getenv("BASE_URL"),
		Timezone:  os.Getenv("TIMEZONE"), // e.g., "Asia/Kolkata"
	}

	// Validate required configuration
	if err := c.validate(); err != nil {
		log.Fatalf("Configuration validation failed: %v", err)
	}

	return c
}

// validate checks all configuration values for correctness
func (c *Config) validate() error {
	if c.DBUrl == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.SMTPHost == "" {
		return fmt.Errorf("SMTP_HOST is required")
	}
	if c.SMTPPort == "" {
		return fmt.Errorf("SMTP_PORT is required")
	}
	// Validate SMTP port is one of the supported values
	if c.SMTPPort != "587" && c.SMTPPort != "465" && c.SMTPPort != "25" {
		return fmt.Errorf("SMTP_PORT must be 587, 465, or 25")
	}
	if c.SMTPUser == "" {
		return fmt.Errorf("SMTP_USER is required")
	}
	if c.SMTPPass == "" {
		return fmt.Errorf("SMTP_PASS is required")
	}
	if c.FromEmail == "" {
		return fmt.Errorf("FROM_EMAIL is required")
	}
	if c.JWTSecret == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters long")
	}
	if c.HTTPPort == "" {
		c.HTTPPort = "8080"
	}
	if c.BaseURL == "" {
		c.BaseURL = "http://localhost:" + c.HTTPPort
	}
	if c.Timezone == "" {
		c.Timezone = "UTC" // Default to UTC
	}
	return nil
}
