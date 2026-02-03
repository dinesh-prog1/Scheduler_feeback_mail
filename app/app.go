package app

import (
	"context"
	"database/sql"
	"log"

	"schedulaer_employee/auth"
	"schedulaer_employee/config"
	"schedulaer_employee/controller"
	"schedulaer_employee/mailer"
	"schedulaer_employee/repository"
	"schedulaer_employee/scheduler"
	"schedulaer_employee/service"
)

type App struct {
	Handler     *controller.Handler
	AuthService auth.TokenService
	Scheduler   *scheduler.Scheduler
}

func New(cfg *config.Config, db *sql.DB) *App {
	repo := repository.NewRepository(db)
	svc := service.NewService(repo)
	authService := auth.New(cfg.JWTSecret)
	handler := controller.New(svc, authService)

	m := mailer.New(
		cfg.SMTPHost,
		cfg.SMTPPort,
		cfg.SMTPUser,
		cfg.SMTPPass,
		cfg.FromEmail,
	)

	s := scheduler.NewWithConfig(repo, m, cfg.BaseURL)

	return &App{
		Handler:     handler,
		AuthService: authService,
		Scheduler:   s,
	}
}

func (a *App) Start(ctx context.Context) error {
	if err := a.Scheduler.Start(ctx); err != nil {
		return err
	}
	log.Println("Scheduler started")
	return nil
}
