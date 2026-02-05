package service

import (
	"context"
	"fmt"
	"time"

	"schedulaer_employee/models"
	"schedulaer_employee/repository"
)

// Valid service names
var validServices = map[string]bool{
	"WhatsApp":    true,
	"Punch":       true,
	"CompanyFeed": true,
	"Payroll":     true,
}

type Service interface {
	ResumeFollowup(ctx context.Context, id int) error
	PauseFollowup(ctx context.Context, id int) error
	GetResponses(ctx context.Context) ([]models.FeedbackRequest, error)
	GetResponsesPaginated(ctx context.Context, limit, offset int) ([]models.FeedbackRequest, error)
	CreateFollowupSchedule(ctx context.Context, f *models.FollowupSchedule) (int, error)
	ValidateAndLoginUser(ctx context.Context, email, password string) (*models.AdminUser, error)
	GetFeedbackByID(ctx context.Context, id int) (*models.FeedbackRequest, error)
	GetPendingFeedbacksByCompany(ctx context.Context, companyID int) ([]models.FeedbackRequest, error)
	GetFeedbackResponses(ctx context.Context, service string) ([]models.FeedbackResponseRow, error)
	SubmitMultiServiceFeedback(ctx context.Context, id int, fb models.MultiServiceFeedback) error
	GetFeedbackItems(ctx context.Context, fid int) ([]models.FeedbackRequest, error)
}

type service struct {
	repo *repository.Repository
}

func NewService(repo *repository.Repository) Service {
	return &service{repo: repo}
}

func (s *service) PauseFollowup(ctx context.Context, followupID int) error {
	if followupID <= 0 {
		return fmt.Errorf("invalid followup id")
	}

	// Business rule:
	// 1) Deactivate followup
	// 2) Cancel all pending feedback requests created by this followup
	return s.repo.PauseFollowupTx(ctx, followupID)
}

func (s *service) GetResponses(ctx context.Context) ([]models.FeedbackRequest, error) {
	return s.repo.GetResponses(ctx)
}

func (s *service) GetResponsesPaginated(ctx context.Context, limit, offset int) ([]models.FeedbackRequest, error) {
	return s.repo.GetResponsesPaginated(ctx, limit, offset)
}

func (s *service) CreateFollowupSchedule(
	ctx context.Context,
	f *models.FollowupSchedule,
) (int, error) {
	// Validation
	if f.CompanyID <= 0 {
		return 0, fmt.Errorf("invalid company ID")
	}
	if f.Frequency != models.FrequencyDaily &&
		f.Frequency != models.FrequencyWeekly &&
		f.Frequency != models.FrequencyMonthly &&
		f.Frequency != models.FrequencyYearly {
		return 0, fmt.Errorf("invalid frequency")
	}
	if f.IntervalValue < 0 {
		return 0, fmt.Errorf("interval value cannot be negative")
	}
	if f.ServiceName == "" {
		return 0, fmt.Errorf("service name is required")
	}
	// Allow "All" or specific services
	if f.ServiceName != "All" && !validServices[f.ServiceName] {
		return 0, fmt.Errorf("invalid service: %s (must be WhatsApp, Punch, CompanyFeed, Payroll, or All)", f.ServiceName)
	}

	return s.repo.CreateFollowupSchedule(ctx, f)
}

// ValidateAndLoginUser validates credentials and returns user for token generation
// This is where all authentication business logic lives
func (s *service) ValidateAndLoginUser(ctx context.Context, email, password string) (*models.AdminUser, error) {
	// Validate input
	if email == "" {
		return nil, fmt.Errorf("email is required")
	}
	if password == "" {
		return nil, fmt.Errorf("password is required")
	}

	// Fetch user from database
	user, err := s.repo.FindAdminByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("invalid credentials")
	}

	// Verify password
	if !s.repo.ValidatePassword(password, user.PasswordHash) {
		return nil, fmt.Errorf("invalid credentials")
	}

	return user, nil
}

// GetFeedbackByID retrieves feedback request for display
func (s *service) GetFeedbackByID(ctx context.Context, id int) (*models.FeedbackRequest, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid feedback ID")
	}
	return s.repo.GetFeedbackRequestByID(ctx, id)
}

// GetPendingFeedbacksByCompany returns pending feedback requests for the company
func (s *service) GetPendingFeedbacksByCompany(ctx context.Context, companyID int) ([]models.FeedbackRequest, error) {
	if companyID <= 0 {
		return nil, fmt.Errorf("invalid company ID")
	}
	return s.repo.GetPendingByCompany(ctx, companyID)
}

// GetFeedbackResponses returns stored feedback responses optionally filtered by service
func (s *service) GetFeedbackResponses(ctx context.Context, service string) ([]models.FeedbackResponseRow, error) {
	return s.repo.GetFeedbackResponses(ctx, service)
}

func (s *service) SubmitMultiServiceFeedback(ctx context.Context, id int, fb models.MultiServiceFeedback) error {
	if id <= 0 {
		return fmt.Errorf("invalid feedback ID")
	}

	// Business validation: ratings must be between 1 and 5 if provided
	if (fb.WhatsAppRating != 0 && (fb.WhatsAppRating < 1 || fb.WhatsAppRating > 5)) ||
		(fb.PunchRating != 0 && (fb.PunchRating < 1 || fb.PunchRating > 5)) ||
		(fb.FeedRating != 0 && (fb.FeedRating < 1 || fb.FeedRating > 5)) ||
		(fb.PayrollRating != 0 && (fb.PayrollRating < 1 || fb.PayrollRating > 5)) {
		return fmt.Errorf("ratings must be between 1 and 5")
	}

	// Ensure at least one rating is provided
	if fb.WhatsAppRating == 0 && fb.PunchRating == 0 && fb.FeedRating == 0 && fb.PayrollRating == 0 {
		return fmt.Errorf("at least one rating must be provided")
	}

	// Validate comment lengths (max 1000 chars)
	if len(fb.WhatsAppComment) > 1000 || len(fb.PunchComment) > 1000 ||
		len(fb.FeedComment) > 1000 || len(fb.PayrollComment) > 1000 {
		return fmt.Errorf("comments must be less than 1000 characters")
	}

	return s.repo.UpdateMultiServiceFeedback(ctx, id, fb, time.Now().UTC())
}

func (s *service) GetFeedbackItems(ctx context.Context, fid int) ([]models.FeedbackRequest, error) {
	// 1️⃣ Get the feedback request
	fr, err := s.repo.GetFeedbackRequestByID(ctx, fid)
	if err != nil {
		return nil, err
	}

	// 2️⃣ Get all pending service feedbacks for that company
	return s.repo.GetPendingByCompany(ctx, fr.CompanyID)
}

func (s *service) ResumeFollowup(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("invalid followup id")
	}

	// Business rule:
	// Resume means enabling future schedules only
	return s.repo.SetFollowupActive(ctx, id, true)
}
