package controller

import (
	"context"
	"sync"
	"time"

	"schedulaer_employee/auth"
	"schedulaer_employee/models"
)

type Handler struct {
	service     Service
	authService auth.TokenService
	rateLimiter map[string][]time.Time
	rateMutex   sync.Mutex
}

type Service interface {
	GetResponses(ctx context.Context) ([]models.FeedbackRequest, error)
	GetResponsesPaginated(ctx context.Context, limit, offset int) ([]models.FeedbackRequest, error)
	CreateFollowupSchedule(ctx context.Context, f *models.FollowupSchedule) (int, error)
	PauseFollowup(ctx context.Context, id int) error
	ValidateAndLoginUser(ctx context.Context, email, password string) (*models.AdminUser, error)
	GetFeedbackByID(ctx context.Context, id int) (*models.FeedbackRequest, error)
	GetPendingFeedbacksByCompany(ctx context.Context, companyID int) ([]models.FeedbackRequest, error)
	SubmitMultiServiceFeedback(ctx context.Context, id int, feedback models.MultiServiceFeedback) error
	GetFeedbackResponses(ctx context.Context, serviceFilter string) ([]models.FeedbackResponseRow, error)
	GetFeedbackItems(ctx context.Context, fid int) ([]models.FeedbackRequest, error)
}

func New(svc Service, authService auth.TokenService) *Handler {
	return &Handler{
		service:     svc,
		authService: authService,
		rateLimiter: make(map[string][]time.Time),
	}
}

// checkRateLimit allows max 20 requests per minute per IP
func (h *Handler) checkRateLimit(ip string) bool {
	h.rateMutex.Lock()
	defer h.rateMutex.Unlock()

	now := time.Now()
	window := now.Add(-time.Minute)

	// Clean old entries
	if times, exists := h.rateLimiter[ip]; exists {
		var valid []time.Time
		for _, t := range times {
			if t.After(window) {
				valid = append(valid, t)
			}
		}
		if len(valid) == 0 {
			delete(h.rateLimiter, ip) // Free memory
		} else {
			h.rateLimiter[ip] = valid
		}
	}

	// Check limit
	if len(h.rateLimiter[ip]) >= 20 {
		return false
	}

	// Add current request
	h.rateLimiter[ip] = append(h.rateLimiter[ip], now)
	return true
}
