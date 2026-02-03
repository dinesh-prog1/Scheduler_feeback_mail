package models

import "time"

// FeedbackType defines the stage of feedback request
type FeedbackType string

const (
	FeedbackTypeInitial  FeedbackType = "INITIAL"
	FeedbackTypeFollowup FeedbackType = "FOLLOWUP"
)

// Frequency defines how often followups are sent
type Frequency string

const (
	FrequencyDaily   Frequency = "DAILY"
	FrequencyWeekly  Frequency = "WEEKLY"
	FrequencyMonthly Frequency = "MONTHLY"
	FrequencyYearly  Frequency = "YEARLY"
)

// Service Names
const (
	ServiceWhatsApp    = "WhatsApp"
	ServiceCompanyFeed = "CompanyFeed"
	ServicePunch       = "Punch"
	ServicePayroll     = "Payroll"
)

type Company struct {
	ID          int       `db:"id" json:"id"`
	CompanyName string    `db:"company_name" json:"company_name"`
	Email       string    `db:"email" json:"email"`
	OnboardedAt time.Time `db:"onboarded_at" json:"onboarded_at"`
}

type FeedbackRequest struct {
	ID               int          `db:"id" json:"id"`
	CompanyID        int          `db:"company_id" json:"company_id"`
	FeedbackType     FeedbackType `db:"feedback_type" json:"feedback_type"`
	ServiceName      string       `db:"service_name" json:"service_name"`
	ScheduledAt      time.Time    `db:"scheduled_at" json:"scheduled_at"`
	MailSent         bool         `db:"mail_sent" json:"mail_sent"`
	MailSentAt       *time.Time   `db:"mail_sent_at" json:"mail_sent_at"`
	ResponseReceived bool         `db:"response_received" json:"response_received"`
	ResponseAt       *time.Time   `db:"response_at" json:"response_at"`
}

type FeedbackResponse struct {
	Rating int    `json:"rating"`
	Text   string `json:"text"`
}

type MultiServiceFeedback struct {
	WhatsAppRating  int    `db:"whatsapp_rating" json:"whatsapp_rating"`
	WhatsAppComment string `db:"whatsapp_comment" json:"whatsapp_comment"`
	PunchRating     int    `db:"punch_rating" json:"punch_rating"`
	PunchComment    string `db:"punch_comment" json:"punch_comment"`
	FeedRating      int    `db:"feed_rating" json:"feed_rating"`
	FeedComment     string `db:"feed_comment" json:"feed_comment"`
	PayrollRating   int    `db:"payroll_rating" json:"payroll_rating"`
	PayrollComment  string `db:"payroll_comment" json:"payroll_comment"`
}

// FeedbackResponseRow represents a row from feedback_responses table
type FeedbackResponseRow struct {
	ID                   int        `db:"id" json:"id"`
	FeedbackRequestID    int        `db:"feedback_request_id" json:"feedback_request_id"`
	CreatedAt            *time.Time `db:"created_at" json:"created_at"`
	MultiServiceFeedback            // Embedded fields
}

type FollowupSchedule struct {
	ID            int        `db:"id" json:"id"`
	CompanyID     int        `db:"company_id" json:"company_id"`
	Frequency     Frequency  `db:"frequency" json:"frequency"`
	IntervalValue int        `db:"interval_value" json:"interval_value"`
	LastSentAt    *time.Time `db:"last_sent_at" json:"last_sent_at"`
	ServiceName   string     `db:"service_name" json:"service_name"`
	NextSendAt    time.Time  `db:"next_send_at" json:"next_send_at"`
	Active        bool       `db:"active" json:"active"`
	CreatedAt     time.Time  `db:"created_at" json:"created_at"`
}
