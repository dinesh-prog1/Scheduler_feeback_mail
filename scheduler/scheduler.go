package scheduler

import (
	"context"
	"fmt"
	"log"
	"time"

	"schedulaer_employee/mailer"
	"schedulaer_employee/models"
	"schedulaer_employee/repository"

	"github.com/robfig/cron/v3"
)

// Scheduler coordinates periodic tasks:
// 1) Insert initial feedback requests: immediately for existing companies (test mode) OR 30 days after onboarding (production mode for new companies)
// 2) Process due followup schedules (create followup feedback requests and update next_send_at)
// 3) Send pending emails discovered by querying feedback_requests where mail_sent=false and scheduled_at<=now()
// The cron job runs every 10 minutes.

type Scheduler struct {
	repo              *repository.Repository
	mailer            mailer.EmailSender
	cron              *cron.Cron
	baseURL           string
	immediateMode     bool // if true, send INITIAL feedback immediately for existing companies
	immediateModeDone bool // flag to ensure immediate mode runs only once on startup
	// mutex to prevent overlapping runs
	// Track goroutine contexts by feedback request ID for cancellation

}

func New(repo *repository.Repository, m mailer.EmailSender) *Scheduler {
	c := cron.New(cron.WithChain())
	return &Scheduler{
		repo:              repo,
		mailer:            m,
		cron:              c,
		baseURL:           "http://localhost:8080",
		immediateMode:     true,
		immediateModeDone: false,
	}
}

// NewWithConfig creates a scheduler with a custom base URL
func NewWithConfig(repo *repository.Repository, m mailer.EmailSender, baseURL string) *Scheduler {
	c := cron.New(cron.WithChain())
	return &Scheduler{
		repo:              repo,
		mailer:            m,
		cron:              c,
		baseURL:           baseURL,
		immediateMode:     true,
		immediateModeDone: false,
	}
}

func (s *Scheduler) Start(ctx context.Context) error {
	// Run immediately once at startup
	go s.runOnce(ctx)

	// Schedule to run daily at 8am UTC
	_, err := s.cron.AddFunc("* * * * *", func() { s.runOnce(ctx) })
	if err != nil {
		return err
	}
	s.cron.Start()
	log.Println("scheduler started: running daily at 8am UTC")
	return nil
}

func (s *Scheduler) Stop() {
	s.cron.Stop()
}

func (s *Scheduler) runOnce(ctx context.Context) {
	log.Println("scheduler tick: checking for initial mails, followups, and pending sends")
	// 1) Insert initial requests: use immediate mode for existing companies on first run, then switch to 30-day for new ones
	if s.immediateMode && !s.immediateModeDone {
		// Test/catchup mode: send initial feedback immediately for all existing companies
		if err := s.repo.InsertInitialImmediate(ctx); err != nil {
			log.Printf("InsertInitialImmediate error: %v", err)
		}
		s.immediateModeDone = true
		log.Println("scheduler: completed immediate mode for existing companies")
	} else {
		// Production mode: send initial feedback 30 days after onboarding for new companies
		if err := s.repo.InsertInitialIfDue(ctx); err != nil {
			log.Printf("InsertInitialIfDue error: %v", err)
		}
	}

	// 2) Process followup schedules: create a feedback_request for each schedule due and update next_send_at
	fups, err := s.repo.GetDueFollowupSchedules(ctx)
	if err != nil {
		log.Printf("GetDueFollowupSchedules error: %v", err)
	} else {
		for _, f := range fups {
			// If service_name is "All", don't set it (feedback form will handle all services)
			serviceName := f.ServiceName
			if serviceName == "All" {
				serviceName = "" // Empty string indicates all services
			}

			fr := &models.FeedbackRequest{
				CompanyID:          f.CompanyID,
				FeedbackType:       models.FeedbackTypeFollowup,
				ServiceName:        serviceName,
				ScheduledAt:        f.NextSendAt,
				MailSent:           false,
				FollowupScheduleID: &f.ID,     // 🔥 THIS IS CHANGE-2
				Status:             "pending", // 🔥 REQUIRED
			}

			if _, err := s.repo.CreateFeedbackRequest(ctx, fr); err != nil {
				log.Printf("CreateFeedbackRequest for followup error: %v", err)
				continue
			}
			// compute next_send_at
			next := computeNextSend(f.NextSendAt, f.Frequency, f.IntervalValue)
			if err := s.repo.UpdateFollowupAfterSend(ctx, f.ID, time.Now().UTC(), next); err != nil {
				log.Printf("UpdateFollowupAfterSend error: %v", err)
			}
		}
	}

	// 3) Fetch pending feedback_requests and send them
	pending, err := s.repo.GetPendingForProcessing(ctx)
	if err != nil {
		log.Printf("GetPendingForProcessing error: %v", err)
		return
	}

	now := time.Now().UTC()

	for _, p := range pending {
		if p.ScheduledAt.After(now) {
			continue
		}

		log.Printf(
			"[Scheduler] Sending feedback ID %d (scheduled_at=%s, now=%s)",
			p.ID,
			p.ScheduledAt.Format(time.RFC3339),
			now.Format(time.RFC3339),
		)

		s.sendFeedbackMail(ctx, p)
	}

}

// computeNextSend calculates next send time based on frequency and interval value
func computeNextSend(from time.Time, frequency models.Frequency, interval int) time.Time {

	n := from

	switch frequency {
	case models.FrequencyDaily:
		if interval == 0 {
			// TEST MODE: every minute
			return n.Add(1 * time.Minute)
		}

		if interval < 0 {
			interval = 1
		}
		return n.AddDate(0, 0, interval)

	case models.FrequencyWeekly:
		if interval <= 0 {
			interval = 1
		}
		return n.AddDate(0, 0, 7*interval)

	case models.FrequencyMonthly:
		if interval <= 0 {
			interval = 1
		}
		return n.AddDate(0, interval, 0)

	case models.FrequencyYearly:
		if interval <= 0 {
			interval = 1
		}
		return n.AddDate(interval, 0, 0)

	default:
		if interval <= 0 {
			interval = 1
		}
		return n.AddDate(0, 0, interval)
	}

}

// sendFeedbackMail sends a feedback request email and updates status with detailed logging
func (s *Scheduler) sendFeedbackMail(ctx context.Context, p models.FeedbackRequest) {
	// get company to obtain email
	c, err := s.repo.GetCompanyByID(ctx, p.CompanyID)
	if err != nil {
		log.Printf("[Scheduler] ERROR: GetCompanyByID failed for feedback ID %d: %v", p.ID, err)
		return
	}

	// Generate feedback link
	feedbackLink := fmt.Sprintf("%s/public/feedback.html?fid=%d", s.baseURL, p.ID)

	// Send professional feedback email with link + service name
	sentAt := time.Now().UTC()
	if err := s.mailer.SendFeedbackRequest(c.Email, c.CompanyName, feedbackLink, p.ServiceName); err != nil {
		log.Printf("[Scheduler] ERROR: Failed to send email to %s (feedback ID %d, service %s): %v", c.Email, p.ID, p.ServiceName, err)
		return
	}

	log.Printf("[Scheduler] SUCCESS: Email sent to %s (company: %s, feedback ID %d, service: %s) at %s",
		c.Email, c.CompanyName, p.ID, p.ServiceName, sentAt.Format("2006-01-02 15:04:05"))

	// Mark as sent
	if err := s.repo.MarkMailSent(ctx, p.ID, sentAt); err != nil {
		log.Printf("[Scheduler] ERROR: Failed to mark mail sent for ID %d: %v", p.ID, err)
		return
	}

	log.Printf("[Scheduler] Feedback ID %d marked as sent", p.ID)
}

// CancelPendingFeedback cancels pending feedback requests for a given followup schedule
// This is called when a followup is paused to stop any sleeping goroutines
