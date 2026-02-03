package scheduler

import (
	"context"
	"fmt"
	"log"
	"sync"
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
	immediateMode     bool       // if true, send INITIAL feedback immediately for existing companies
	immediateModeDone bool       // flag to ensure immediate mode runs only once on startup
	mu                sync.Mutex // mutex to prevent overlapping runs
}

func New(repo *repository.Repository, m mailer.EmailSender) *Scheduler {
	c := cron.New(cron.WithChain())
	return &Scheduler{repo: repo, mailer: m, cron: c, baseURL: "http://localhost:8080", immediateMode: true, immediateModeDone: false}
}

// NewWithConfig creates a scheduler with a custom base URL
func NewWithConfig(repo *repository.Repository, m mailer.EmailSender, baseURL string) *Scheduler {
	c := cron.New(cron.WithChain())
	return &Scheduler{repo: repo, mailer: m, cron: c, baseURL: baseURL, immediateMode: true, immediateModeDone: false}
}

func (s *Scheduler) Start(ctx context.Context) error {
	// Run immediately once at startup
	go s.runOnce(ctx)

	// Schedule to run every 10 minutes
	_, err := s.cron.AddFunc("0 8 * * * *", func() { s.runOnce(ctx) })
	if err != nil {
		return err
	}
	s.cron.Start()
	log.Println("scheduler started: running every 10min")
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
			fr := &models.FeedbackRequest{
				CompanyID:    f.CompanyID,
				FeedbackType: models.FeedbackTypeFollowup,
				ServiceName:  f.ServiceName,
				ScheduledAt:  f.NextSendAt,
				MailSent:     false,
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
	for _, p := range pending {
		// get company to obtain email
		c, err := s.repo.GetCompanyByID(ctx, p.CompanyID)
		if err != nil {
			log.Printf("GetCompanyByID error: %v", err)
			continue
		}
		// Generate feedback link
		feedbackLink := fmt.Sprintf("%s/public/feedback.html?fid=%d", s.baseURL, p.ID)
		// Send professional feedback email with link + service name
		if err := s.mailer.SendFeedbackRequest(c.Email, c.CompanyName, feedbackLink, p.ServiceName); err != nil {
			log.Printf("sending email to %s failed: %v", c.Email, err)
			continue
		}
		// Mark as sent
		if err := s.repo.MarkMailSent(ctx, p.ID, time.Now().UTC()); err != nil {
			log.Printf("ERROR: Failed to mark mail sent for id %d: %v", p.ID, err)
			continue // Skip this one, don't continue with next email
		}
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
