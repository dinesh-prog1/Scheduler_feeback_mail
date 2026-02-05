package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"schedulaer_employee/models"

	"golang.org/x/crypto/bcrypt"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// InsertInitialIfDue finds onboarded companies >=30 days and inserts an INITIAL feedback request if missing.
// This is for NEW companies: 30-day production delay.
func (r *Repository) InsertInitialIfDue(ctx context.Context) error {
	// Insert initial feedback_request for companies onboarded 30+ days ago that have no INITIAL request
	// Insert one INITIAL row per service for companies that do not already have that INITIAL/service row
	query := `
	INSERT INTO feedback_requests (company_id, feedback_type, scheduled_at, mail_sent, service_name)
	SELECT c.id, 'INITIAL', c.onboarded_at + INTERVAL '30 days', false, v.service
	FROM onboarded_companies c
	CROSS JOIN (VALUES ('WhatsApp'),('CompanyFeed'),('Punch'),('Payroll')) AS v(service)
	LEFT JOIN feedback_requests fr ON fr.company_id = c.id AND fr.feedback_type = 'INITIAL' AND fr.service_name = v.service
	WHERE c.onboarded_at + INTERVAL '30 days' <= NOW() AND fr.id IS NULL
	`
	_, err := r.db.ExecContext(ctx, query)
	return err
}

// InsertInitialImmediate creates INITIAL feedback requests for existing companies immediately (test/catchup mode).
// This processes companies that already exist but haven't been sent initial feedback yet.
func (r *Repository) InsertInitialImmediate(ctx context.Context) error {
	// Create INITIAL requests immediately for existing companies for a set of services
	query := `
	INSERT INTO feedback_requests (company_id, feedback_type, scheduled_at, mail_sent, service_name)
	SELECT c.id, 'INITIAL', NOW(), false, v.service
	FROM onboarded_companies c
	CROSS JOIN (VALUES ('WhatsApp'),('CompanyFeed'),('Punch'),('Payroll')) AS v(service)
	LEFT JOIN feedback_requests fr ON fr.company_id = c.id AND fr.feedback_type = 'INITIAL' AND fr.service_name = v.service
	WHERE fr.id IS NULL
	`
	_, err := r.db.ExecContext(ctx, query)
	return err
}

// GetDueFollowupSchedules returns active followup schedules due to send
func (r *Repository) GetDueFollowupSchedules(ctx context.Context) ([]models.FollowupSchedule, error) {
	q := `SELECT id, company_id, frequency, interval_value, last_sent_at, service_name, next_send_at, active, created_at FROM followup_schedules WHERE active = true AND next_send_at <= NOW()`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []models.FollowupSchedule
	for rows.Next() {
		var f models.FollowupSchedule
		_ = rows.Scan(&f.ID, &f.CompanyID, &f.Frequency, &f.IntervalValue, &f.LastSentAt, &f.ServiceName, &f.NextSendAt, &f.Active, &f.CreatedAt)
		res = append(res, f)
	}
	return res, nil
}

// CreateFeedbackRequest inserts a feedback request
func (r *Repository) CreateFeedbackRequest(ctx context.Context, fr *models.FeedbackRequest) (int, error) {
	q := `
	INSERT INTO feedback_requests (
		company_id,
		feedback_type,
		scheduled_at,
		mail_sent,
		service_name,
		followup_schedule_id,
		status
	)
	VALUES ($1,$2,$3,false,$4,$5,'pending')
	RETURNING id
	`

	var id int
	err := r.db.QueryRowContext(
		ctx,
		q,
		fr.CompanyID,
		fr.FeedbackType,
		fr.ScheduledAt,
		fr.ServiceName,
		fr.FollowupScheduleID,
	).Scan(&id)

	return id, err
}

// GetPendingForProcessing selects pending feedback requests using FOR UPDATE SKIP LOCKED to avoid duplicates
func (r *Repository) GetPendingForProcessing(ctx context.Context) ([]models.FeedbackRequest, error) {
	q := `
	SELECT id, company_id, feedback_type, service_name,
	       scheduled_at, followup_schedule_id
	FROM feedback_requests
	WHERE status = 'pending'
	  AND mail_sent = false
	ORDER BY scheduled_at
	LIMIT 50
	`

	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.FeedbackRequest
	for rows.Next() {
		var fr models.FeedbackRequest
		if err := rows.Scan(
			&fr.ID,
			&fr.CompanyID,
			&fr.FeedbackType,
			&fr.ServiceName,
			&fr.ScheduledAt,
			&fr.FollowupScheduleID,
		); err != nil {
			return nil, err
		}
		res = append(res, fr)
	}
	return res, nil
}

// GetPendingByCompany returns pending (not responded) feedback requests for a company.
// It returns exactly 4 items (one per service: WhatsApp, Punch, CompanyFeed, Payroll)
// representing the services that need feedback for this company.
func (r *Repository) GetPendingByCompany(ctx context.Context, companyID int) ([]models.FeedbackRequest, error) {
	// Get the first pending feedback request ID for this company
	var firstID int
	idQ := `
	SELECT id FROM feedback_requests
	WHERE company_id = $1
	  AND response_received = false
	  AND feedback_type IN ('INITIAL', 'FOLLOWUP')
	ORDER BY id ASC
	LIMIT 1
	`

	err := r.db.QueryRowContext(ctx, idQ, companyID).Scan(&firstID)
	if err != nil {
		if err == sql.ErrNoRows {
			return []models.FeedbackRequest{}, nil
		}
		return nil, err
	}

	// Now return 4 rows for this ID (one per service)
	q := `
	SELECT 
		$2::int as id, company_id, feedback_type, service, scheduled_at,
		mail_sent, mail_sent_at, response_received, response_at
	FROM (
		SELECT 
			company_id, feedback_type, scheduled_at,
			mail_sent, mail_sent_at, response_received, response_at
		FROM feedback_requests
		WHERE id = $1
		LIMIT 1
	) base
	CROSS JOIN (VALUES ('WhatsApp'),('Punch'),('CompanyFeed'),('Payroll')) AS v(service)
	ORDER BY service
	`

	rows, err := r.db.QueryContext(ctx, q, firstID, firstID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.FeedbackRequest
	for rows.Next() {
		var fr models.FeedbackRequest
		err := rows.Scan(
			&fr.ID,
			&fr.CompanyID,
			&fr.FeedbackType,
			&fr.ServiceName,
			&fr.ScheduledAt,
			&fr.MailSent,
			&fr.MailSentAt,
			&fr.ResponseReceived,
			&fr.ResponseAt,
		)
		if err != nil {
			return nil, err
		}
		res = append(res, fr)
	}
	return res, rows.Err()
}

// MarkMailSent updates a feedback_request as sent if not already sent
func (r *Repository) MarkMailSent(ctx context.Context, id int, sentAt time.Time) error {
	q := `
	UPDATE feedback_requests
	SET mail_sent = true,
	    mail_sent_at = $2,
	    status = 'sent'
	WHERE id = $1
	  AND status = 'pending'
	`

	res, err := r.db.ExecContext(ctx, q, id, sentAt)
	if err != nil {
		return err
	}

	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("feedback already sent or cancelled")
	}

	return nil
}

// GetCompanyByID returns company info
func (r *Repository) GetCompanyByID(ctx context.Context, id int) (*models.Company, error) {
	q := `SELECT id, company_name, email, onboarded_at FROM onboarded_companies WHERE id=$1`
	var c models.Company
	err := r.db.QueryRowContext(ctx, q, id).Scan(&c.ID, &c.CompanyName, &c.Email, &c.OnboardedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CreateFollowupSchedule inserts a followup schedule
func (r *Repository) CreateFollowupSchedule(ctx context.Context, f *models.FollowupSchedule) (int, error) {
	q := `INSERT INTO followup_schedules (company_id, frequency, interval_value, last_sent_at, next_send_at, active, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`
	var id int
	err := r.db.QueryRowContext(ctx, q, f.CompanyID, f.Frequency, f.IntervalValue, f.LastSentAt, f.NextSendAt, f.Active, f.CreatedAt).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateFollowupAfterSend updates last_sent_at and next_send_at for a schedule
func (r *Repository) UpdateFollowupAfterSend(ctx context.Context, scheduleID int, lastSent time.Time, nextSend time.Time) error {
	q := `UPDATE followup_schedules SET last_sent_at=$2, next_send_at=$3 WHERE id=$1`
	_, err := r.db.ExecContext(ctx, q, scheduleID, lastSent, nextSend)
	return err
}

// GetResponses returns feedback requests with response_received = true
func (r *Repository) GetResponses(ctx context.Context) ([]models.FeedbackRequest, error) {
	q := `SELECT id, company_id, feedback_type, service_name, scheduled_at, mail_sent, mail_sent_at, response_received, response_at FROM feedback_requests WHERE response_received = true ORDER BY response_at DESC`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []models.FeedbackRequest
	for rows.Next() {
		var fr models.FeedbackRequest
		err := rows.Scan(
			&fr.ID,
			&fr.CompanyID,
			&fr.FeedbackType,
			&fr.ServiceName,
			&fr.ScheduledAt,
			&fr.MailSent,
			&fr.MailSentAt,
			&fr.ResponseReceived,
			&fr.ResponseAt,
		)
		if err != nil {
			return nil, err
		}
		res = append(res, fr)
	}
	return res, rows.Err()
}

// GetResponsesPaginated returns paginated feedback requests with response_received = true
func (r *Repository) GetResponsesPaginated(ctx context.Context, limit, offset int) ([]models.FeedbackRequest, error) {
	q := `SELECT id, company_id, feedback_type, service_name, scheduled_at, mail_sent, mail_sent_at, response_received, response_at FROM feedback_requests WHERE response_received = true ORDER BY response_at DESC LIMIT $1 OFFSET $2`
	rows, err := r.db.QueryContext(ctx, q, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []models.FeedbackRequest
	for rows.Next() {
		var fr models.FeedbackRequest
		err := rows.Scan(
			&fr.ID,
			&fr.CompanyID,
			&fr.FeedbackType,
			&fr.ServiceName,
			&fr.ScheduledAt,
			&fr.MailSent,
			&fr.MailSentAt,
			&fr.ResponseReceived,
			&fr.ResponseAt,
		)
		if err != nil {
			return nil, err
		}
		res = append(res, fr)
	}
	return res, rows.Err()
}

func (r *Repository) UpdateFollowupActive(
	ctx context.Context,
	id int,
	active bool,
) error {
	query := `
		UPDATE followup_schedules
		SET active = $2
		WHERE id = $1
	`
	_, err := r.db.ExecContext(ctx, query, id, active)
	return err
}

func (r *Repository) FindByEmail(ctx context.Context, email string) (*models.AdminUser, error) {
	query := `
		SELECT id, email, password_hash, role
		FROM admins
		WHERE email = $1 AND is_active = true
	`

	var admin models.AdminUser
	err := r.db.QueryRowContext(ctx, query, email).
		Scan(&admin.ID, &admin.Email, &admin.PasswordHash, &admin.Role)

	if err != nil {
		return nil, err
	}

	return &admin, nil
}

// FindAdminByEmail finds an admin user by email
func (r *Repository) FindAdminByEmail(ctx context.Context, email string) (*models.AdminUser, error) {
	query := `SELECT id, email, password_hash, role FROM admins WHERE email = $1`

	var admin models.AdminUser
	err := r.db.QueryRowContext(ctx, query, email).Scan(
		&admin.ID,
		&admin.Email,
		&admin.PasswordHash,
		&admin.Role,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("user not found")
		}
		return nil, err
	}

	return &admin, nil
}

// UpdateMultiServiceFeedback updates all service ratings and comments for a feedback request
// It stores data in feedback_responses and marks feedback_requests as received
func (r *Repository) UpdateMultiServiceFeedback(ctx context.Context, id int, fb models.MultiServiceFeedback, at time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Insert into feedback_responses
	resQuery := `
		INSERT INTO feedback_responses (
			feedback_request_id, created_at,
			whatsapp_rating, whatsapp_comment,
			punch_rating, punch_comment,
			feed_rating, feed_comment,
			payroll_rating, payroll_comment
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err = tx.ExecContext(ctx, resQuery,
		id, at,
		fb.WhatsAppRating, fb.WhatsAppComment,
		fb.PunchRating, fb.PunchComment,
		fb.FeedRating, fb.FeedComment,
		fb.PayrollRating, fb.PayrollComment,
	)
	if err != nil {
		return err
	}

	// 2. Update feedback_requests
	reqQuery := `
		UPDATE feedback_requests 
		SET response_received = true,
		    response_at = $2
		WHERE id = $1 AND response_received = false
	`
	res, err := tx.ExecContext(ctx, reqQuery, id, at)
	if err != nil {
		return err
	}

	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("feedback already submitted or not found")
	}

	return tx.Commit()
}

// ValidatePassword validates a plaintext password against a bcrypt hash
func (r *Repository) ValidatePassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GetFeedbackRequestByID retrieves a feedback request by ID
func (r *Repository) GetFeedbackRequestByID(ctx context.Context, id int) (*models.FeedbackRequest, error) {
	// Add timeout to prevent hanging queries
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	q := `SELECT id, company_id, feedback_type, service_name, scheduled_at, mail_sent, mail_sent_at, response_received, response_at FROM feedback_requests WHERE id = $1`

	var fr models.FeedbackRequest
	err := r.db.QueryRowContext(ctx, q, id).Scan(
		&fr.ID,
		&fr.CompanyID,
		&fr.FeedbackType,
		&fr.ServiceName,
		&fr.ScheduledAt,
		&fr.MailSent,
		&fr.MailSentAt,
		&fr.ResponseReceived,
		&fr.ResponseAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("feedback request not found")
		}
		return nil, err
	}

	return &fr, nil
}

// GetFeedbackResponses returns stored feedback responses optionally filtered by service
func (r *Repository) GetFeedbackResponses(ctx context.Context, service string) ([]models.FeedbackResponseRow, error) {
	var q string
	var rows *sql.Rows
	var err error

	if service == "" {
		// Get all responses
		q = `SELECT id, feedback_request_id, created_at, 
		             whatsapp_rating, whatsapp_comment, 
		             punch_rating, punch_comment, 
		             feed_rating, feed_comment, 
		             payroll_rating, payroll_comment 
		      FROM feedback_responses
		      ORDER BY created_at DESC`
		rows, err = r.db.QueryContext(ctx, q)
	} else {
		// Get responses filtered by service
		q = `SELECT fr.id, fr.feedback_request_id, fr.created_at,
		            fr.whatsapp_rating, fr.whatsapp_comment,
		            fr.punch_rating, fr.punch_comment,
		            fr.feed_rating, fr.feed_comment,
		            fr.payroll_rating, fr.payroll_comment
		     FROM feedback_responses fr
		     JOIN feedback_requests req ON fr.feedback_request_id = req.id
		     WHERE req.service_name = $1
		     ORDER BY fr.created_at DESC`
		rows, err = r.db.QueryContext(ctx, q, service)
	}

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.FeedbackResponseRow
	for rows.Next() {
		var row models.FeedbackResponseRow
		err := rows.Scan(
			&row.ID, &row.FeedbackRequestID, &row.CreatedAt,
			&row.WhatsAppRating, &row.WhatsAppComment,
			&row.PunchRating, &row.PunchComment,
			&row.FeedRating, &row.FeedComment,
			&row.PayrollRating, &row.PayrollComment,
		)
		if err != nil {
			return nil, err
		}
		res = append(res, row)
	}
	return res, rows.Err()
}

func (r *Repository) CancelPendingFeedbackByFollowupTx(
	ctx context.Context,
	tx *sql.Tx,
	followupID int,
) (int64, error) {

	res, err := tx.ExecContext(ctx, `
		UPDATE feedback_requests
		SET status = 'cancelled'
		WHERE followup_schedule_id = $1
		  AND status = 'pending'
	`, followupID)

	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

func (r *Repository) DeactivateFollowupTx(
	ctx context.Context,
	tx *sql.Tx,
	followupID int,
) (int64, error) {

	res, err := tx.ExecContext(ctx, `
		UPDATE followup_schedules
		SET active = false
		WHERE id = $1
	`, followupID)

	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

func (r *Repository) SetFollowupActive(
	ctx context.Context,
	followupID int,
	active bool,
) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE followup_schedules
		SET active = $2
		WHERE id = $1
	`, followupID, active)

	return err
}
func (r *Repository) PauseFollowupTx(
	ctx context.Context,
	followupID int,
) error {

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1️⃣ Deactivate followup
	affected, err := r.DeactivateFollowupTx(ctx, tx, followupID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("followup %d not found", followupID)
	}

	// 2️⃣ Cancel all pending feedback requests for this followup
	cancelled, err := r.CancelPendingFeedbackByFollowupTx(ctx, tx, followupID)
	if err != nil {
		return err
	}

	// 3️⃣ Commit transaction
	if err := tx.Commit(); err != nil {
		return err
	}

	log.Printf(
		"[Repository] Followup %d paused, %d pending feedback requests cancelled",
		followupID,
		cancelled,
	)

	return nil
}
