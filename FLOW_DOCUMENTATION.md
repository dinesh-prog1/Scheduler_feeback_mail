# Scheduler Employee Feedback System - Complete Code Flow Documentation

## Overview
This document explains the complete flow of the Scheduler Employee Feedback System, from startup to feedback submission and admin management. Each step includes code references and explanations of what triggers what.

## 1. System Startup Flow

### Step 1.1: Application Entry Point (`main.go`)
```go
func main() {
    cfg := config.Load()  // Load environment variables

    db, err := sql.Open("pgx", cfg.DBUrl)  // Connect to PostgreSQL
    if err != nil {
        log.Fatalf("db open: %v", err)
    }
    defer db.Close()

    // Configure connection pool
    db.SetMaxOpenConns(20)
    db.SetMaxIdleConns(5)
    db.SetConnMaxLifetime(30 * time.Minute)

    application := app.New(cfg, db)  // Initialize app with dependencies

    ctx := context.Background()
    if err := application.Start(ctx); err != nil {  // Start scheduler
        log.Fatalf("start app: %v", err)
    }

    // Setup HTTP routes and static file serving
    apiHandler := router.New(application.Handler, application.AuthService)
    rootMux := http.NewServeMux()
    rootMux.Handle("/", apiHandler)
    rootMux.Handle("/public/", http.StripPrefix("/public/", http.FileServer(http.Dir("./public"))))

    // Start HTTP server
    srv := &http.Server{
        Addr:    ":" + cfg.HTTPPort,
        Handler: rootMux,
    }
    log.Printf("starting HTTP server on %s", srv.Addr)
    log.Fatal(srv.ListenAndServe())
}
```

**What happens:**
- `config.Load()` reads environment variables (DATABASE_URL, SMTP settings, etc.)
- Database connection established with connection pooling
- `app.New()` creates all components (repository, service, mailer, scheduler)
- `application.Start()` triggers scheduler initialization
- HTTP server starts on configured port, serving API routes and static files

### Step 1.2: App Initialization (`app/app.go`)
```go
func New(cfg *config.Config, db *sql.DB) *App {
    repo := repository.NewRepository(db)
    svc := service.NewService(repo)
    authService := auth.New(cfg.JWTSecret)
    handler := controller.New(svc, authService)

    m := mailer.New(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass, cfg.FromEmail)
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
```

**What happens:**
- Repository layer initialized with DB connection
- Service layer wraps repository with business logic
- Auth service created for JWT handling
- HTTP handlers created with service and auth dependencies
- Mailer configured with SMTP settings
- Scheduler created with repository, mailer, and base URL
- Scheduler.Start() begins the scheduling loop

## 2. Scheduler Flow (Runs Every 10 Minutes)

### Step 2.1: Scheduler Initialization (`scheduler/scheduler.go`)
```go
func (s *Scheduler) Start(ctx context.Context) error {
    // Run immediately once at startup
    go s.runOnce(ctx)

    // Schedule to run every 10 minutes
    _, err := s.cron.AddFunc("@every 10m", func() { s.runOnce(ctx) })
    if err != nil {
        return err
    }
    s.cron.Start()
    log.Println("scheduler started: running every 10min")
    return nil
}
```

**What happens:**
- `runOnce()` executes immediately on startup
- Cron job scheduled to run every 10 minutes
- Each run processes initial feedback, followups, and email sending

### Step 2.2: Main Scheduler Logic (`scheduler/scheduler.go`)
```go
func (s *Scheduler) runOnce(ctx context.Context) {
    log.Println("scheduler tick: checking for initial mails, followups, and pending sends")

    // 1) Insert initial requests: use immediate mode for existing companies on first run
    if s.immediateMode && !s.immediateModeDone {
        if err := s.repo.InsertInitialImmediate(ctx); err != nil {
            log.Printf("InsertInitialImmediate error: %v", err)
        }
        s.immediateModeDone = true
    } else {
        // Production mode: 30-day delay for new companies
        if err := s.repo.InsertInitialIfDue(ctx); err != nil {
            log.Printf("InsertInitialIfDue error: %v", err)
        }
    }

    // 2) Process due followups
    fups, err := s.repo.GetDueFollowupSchedules(ctx)
    if err != nil {
        log.Printf("GetDueFollowupSchedules error: %v", err)
    } else {
        for _, f := range fups {
            // Create new feedback request
            fr := &models.FeedbackRequest{
                CompanyID:    f.CompanyID,
                FeedbackType: "FOLLOWUP",
                ServiceName:  f.ServiceName,
                ScheduledAt:  f.NextSendAt,
                MailSent:     false,
            }
            if _, err := s.repo.CreateFeedbackRequest(ctx, fr); err != nil {
                log.Printf("CreateFeedbackRequest for followup error: %v", err)
                continue
            }
            // Update followup schedule
            next := computeNextSend(f.NextSendAt, f.Frequency, f.IntervalValue)
            if err := s.repo.UpdateFollowupAfterSend(ctx, f.ID, time.Now().UTC(), next); err != nil {
                log.Printf("UpdateFollowupAfterSend error: %v", err)
            }
        }
    }

    // 3) Send pending emails
    pending, err := s.repo.GetPendingForProcessing(ctx)
    if err != nil {
        log.Printf("GetPendingForProcessing error: %v", err)
        return
    }
    for _, p := range pending {
        // Get company details
        c, err := s.repo.GetCompanyByID(ctx, p.CompanyID)
        if err != nil {
            log.Printf("GetCompanyByID error: %v", err)
            continue
        }
        // Generate feedback link
        feedbackLink := fmt.Sprintf("%s/public/feedback.html?fid=%d", s.baseURL, p.ID)
        // Send email
        if err := s.mailer.SendFeedbackRequest(c.Email, c.CompanyName, feedbackLink, p.ServiceName); err != nil {
            log.Printf("sending email to %s failed: %v", c.Email, err)
            continue
        }
        // Mark as sent
        if err := s.repo.MarkMailSent(ctx, p.ID, time.Now().UTC()); err != nil {
            log.Printf("MarkMailSent error for id %d: %v", p.ID, err)
        }
    }
}
```

**What happens:**
1. **Initial Feedback Creation**: On first run, creates immediate feedback for existing companies. Subsequent runs create 30-day delayed feedback for new companies.
2. **Followup Processing**: Finds due followups, creates new feedback requests, updates next send times.
3. **Email Sending**: Processes pending feedback requests, generates links, sends emails, marks as sent.

### Step 2.3: Database Operations (`repository/repository.go`)
```go
// InsertInitialImmediate - Creates immediate feedback for existing companies
func (r *Repository) InsertInitialImmediate(ctx context.Context) error {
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

// GetPendingForProcessing - Gets unsent feedback requests
func (r *Repository) GetPendingForProcessing(ctx context.Context) ([]models.FeedbackRequest, error) {
    q := `SELECT id, company_id, feedback_type, service_name, scheduled_at, mail_sent, mail_sent_at, response_received, response_at
          FROM feedback_requests
          WHERE mail_sent = false AND scheduled_at <= NOW()
          ORDER BY scheduled_at ASC`
    // ... query execution
}
```

**What happens:**
- SQL queries insert feedback requests for companies
- Pending requests are retrieved based on scheduling criteria
- Database state updated after email sending

## 3. Email Sending Flow

### Step 3.1: Mailer Implementation (`mailer/mailer.go`)
```go
func (m *Mailer) SendFeedbackRequest(to, companyName, feedbackLink, serviceName string) error {
    subject := fmt.Sprintf("%s - We value your feedback on %s", companyName, serviceName)
    body := fmt.Sprintf(`Dear %s,

Thank you for your business. We value your feedback on our %s service...

Please take a few minutes to share your feedback: %s

...`, companyName, serviceName, feedbackLink)

    return m.Send(to, subject, body)
}

func (m *Mailer) Send(to, subject, body string) error {
    addr := m.Host + ":" + m.Port
    msg := "From: " + m.From + "\r\n" +
        "To: " + to + "\r\n" +
        "Subject: " + subject + "\r\n" +
        "Content-Type: text/plain; charset=utf-8\r\n" +
        "\r\n" +
        body

    // Choose SMTP method based on port
    if m.Port == "587" {
        return m.sendWithTLS(addr, m.From, []string{to}, []byte(msg))
    }
    if m.Port == "465" {
        return m.sendWithSSL(addr, m.From, []string{to}, []byte(msg))
    }
    // Fallback to port 25
    auth := smtp.PlainAuth("", m.Username, m.Password, m.Host)
    return smtp.SendMail(addr, auth, m.From, []string{to}, []byte(msg))
}
```

**What happens:**
- Professional email generated with company name and service-specific content
- Feedback link embedded in email body
- SMTP connection established based on port (587=STARTTLS, 465=SSL, 25=plain)
- Email sent via Gmail SMTP servers

## 4. Feedback Submission Flow

### Step 4.1: User Receives Email and Clicks Link
- Email contains link: `http://localhost:8080/public/feedback.html?fid={feedback_request_id}`
- Static file server (`main.go`) serves the HTML form

### Step 4.2: Feedback Form Display (`public/feedback.html`)
```html
<!-- Multi-service feedback form -->
<form id="feedbackForm">
    <h3>WhatsApp Service Feedback</h3>
    <select name="whatsapp_rating" required>
        <option value="">Select Rating</option>
        <option value="1">1 - Very Poor</option>
        <!-- ... -->
        <option value="5">5 - Excellent</option>
    </select>
    <textarea name="whatsapp_comment" placeholder="Comments..."></textarea>

    <!-- Similar sections for Punch, Feed, Payroll services -->

    <button type="submit">Submit Feedback</button>
</form>

<script>
document.getElementById('feedbackForm').addEventListener('submit', async (e) => {
    e.preventDefault();
    const formData = new FormData(e.target);
    const data = {
        whatsapp_rating: parseInt(formData.get('whatsapp_rating')),
        whatsapp_comment: formData.get('whatsapp_comment'),
        // ... other services
    };

    const urlParams = new URLSearchParams(window.location.search);
    const fid = urlParams.get('fid');

    const response = await fetch(`/feedback/${fid}/multi-response`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(data)
    });

    if (response.ok) {
        alert('Thank you for your feedback!');
    } else {
        alert('Error submitting feedback');
    }
});
</script>
```

**What happens:**
- HTML form loads with feedback request ID from URL parameter
- User fills ratings (1-5) and comments for each service
- JavaScript collects form data and submits via API

### Step 4.3: API Request Processing (`router/router.go`)
```go
mux.HandleFunc("/feedback/", func(w http.ResponseWriter, r *http.Request) {
    log.Println("➡️ ROUTER HIT:", r.Method, r.URL.Path)

    if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/multi-response") {
        h.SubmitMultiServiceFeedback(w, r)
        return
    }

    http.Error(w, "not found", http.StatusNotFound)
})
```

**What happens:**
- Router matches POST `/feedback/{fid}/multi-response` pattern
- Request forwarded to `SubmitMultiServiceFeedback` handler

### Step 4.4: Feedback Submission Handler (`controller/feedback_controller.go`)
```go
func (h *Handler) SubmitMultiServiceFeedback(w http.ResponseWriter, r *http.Request) {
    // Extract feedback ID from URL
    parts := strings.Split(r.URL.Path, "/")
    if len(parts) != 4 {
        http.Error(w, "invalid path", http.StatusBadRequest)
        return
    }
    id, err := strconv.Atoi(parts[2])
    if err != nil {
        http.Error(w, "invalid feedback id", http.StatusBadRequest)
        return
    }

    // Parse JSON request body
    var fb models.MultiServiceFeedback
    if err := json.NewDecoder(r.Body).Decode(&fb); err != nil {
        http.Error(w, "invalid request body", http.StatusBadRequest)
        return
    }

    // Validate input
    if id <= 0 {
        http.Error(w, "invalid feedback ID", http.StatusBadRequest)
        return
    }
    // ... validation for ratings and comments

    // Submit feedback
    if err := h.service.SubmitMultiServiceFeedback(r.Context(), id, fb); err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }

    w.WriteHeader(http.StatusOK)
    w.Write([]byte("Feedback submitted successfully"))
}
```

**What happens:**
- URL parsed to extract feedback request ID
- JSON body decoded into `MultiServiceFeedback` struct
- Input validation performed
- Service layer called to process submission

### Step 4.5: Service Layer Processing (`service/service.go`)
```go
func (s *Service) SubmitMultiServiceFeedback(ctx context.Context, id int, fb models.MultiServiceFeedback) error {
    if id <= 0 {
        return fmt.Errorf("invalid feedback ID")
    }
    return s.repo.UpdateMultiServiceFeedback(ctx, id, fb, time.Now().UTC())
}
```

**What happens:**
- Business logic validation
- Repository called to update database

### Step 4.6: Database Update (`repository/repository.go`)
```go
func (r *Repository) UpdateMultiServiceFeedback(ctx context.Context, id int, fb models.MultiServiceFeedback, at time.Time) error {
    tx, err := r.db.BeginTx(ctx, nil)
    if err != nil {
        return err
    }
    defer tx.Rollback()

    // Insert feedback response
    fbQuery := `
        INSERT INTO feedback_responses (feedback_request_id, created_at, whatsapp_rating, whatsapp_comment, ...)
        VALUES ($1, $2, $3, $4, ...)
    `
    if _, err := tx.ExecContext(ctx, fbQuery, id, at, fb.WhatsAppRating, fb.WhatsAppComment, ...); err != nil {
        return err
    }

    // Update feedback_requests table
    reqQuery := `
        UPDATE feedback_requests
        SET response_received = true, response_at = $2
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
```

**What happens:**
- Transaction started for data consistency
- Feedback response inserted into `feedback_responses` table
- `feedback_requests` table updated to mark response as received
- Transaction committed

## 5. Admin Management Flow

### Step 5.1: Admin Authentication (`controller/auth_controller.go`)
```go
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
    var creds struct {
        Email    string `json:"email"`
        Password string `json:"password"`
    }
    if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
        http.Error(w, "invalid request", http.StatusBadRequest)
        return
    }

    user, err := h.service.ValidateAndLoginUser(r.Context(), creds.Email, creds.Password)
    if err != nil {
        http.Error(w, "invalid credentials", http.StatusUnauthorized)
        return
    }

    token, err := h.authService.GenerateToken(user.ID, user.Email)
    if err != nil {
        http.Error(w, "token generation failed", http.StatusInternalServerError)
        return
    }

    json.NewEncoder(w).Encode(map[string]string{"token": token})
}
```

**What happens:**
- Admin credentials validated against database
- JWT token generated and returned

### Step 5.2: Admin API Access (`router/router.go`)
```go
// JWT middleware
authMiddleware := middleware.JWTAuth(authService)

// Admin endpoints
mux.Handle("/admin/responses", authMiddleware(http.HandlerFunc(h.ListResponses)))
mux.Handle("/admin/followups", authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    if r.Method == http.MethodPost {
        h.CreateFollowup(w, r)
        return
    }
    http.NotFound(w, r)
})))
```

**What happens:**
- JWT middleware validates tokens on admin routes
- Requests without valid tokens are rejected

### Step 5.3: Viewing Responses (`controller/admin_controller.go`)
```go
func (h *Handler) ListFeedbackResponses(w http.ResponseWriter, r *http.Request) {
    service := r.URL.Query().Get("service")
    res, err := h.service.GetFeedbackResponses(r.Context(), service)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(res)
}
```

**What happens:**
- Service layer retrieves feedback responses from database
- JSON response returned to admin dashboard

### Step 5.4: Creating Followups (`controller/admin_controller.go`)
```go
func (h *Handler) CreateFollowup(w http.ResponseWriter, r *http.Request) {
    var in struct {
        CompanyID     int    `json:"company_id"`
        Frequency     string `json:"frequency"`
        IntervalValue int    `json:"interval_value"`
        NextSendAt    string `json:"next_send_at"`
    }
    if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
        w.WriteHeader(http.StatusBadRequest)
        w.Write([]byte("invalid body"))
        return
    }

    f := &models.FollowupSchedule{
        CompanyID:     in.CompanyID,
        Frequency:     in.Frequency,
        IntervalValue: in.IntervalValue,
        NextSendAt:    time.Now().UTC(),
        Active:        true,
        CreatedAt:     time.Now().UTC(),
    }
    id, err := h.service.CreateFollowupSchedule(context.Background(), f)
    if err != nil {
        w.WriteHeader(http.StatusInternalServerError)
        w.Write([]byte(err.Error()))
        return
    }
    w.WriteHeader(http.StatusCreated)
    w.Write([]byte(strconv.Itoa(id)))
}
```

**What happens:**
- Followup schedule created in database
- Scheduler will process it on next run (every 10 minutes)

## Complete Flow Summary

1. **Startup**: `main.go` → `config.Load()` → DB connect → `app.New()` → `scheduler.Start()` → HTTP server
2. **Scheduling**: Every 10min → `runOnce()` → Insert initial feedback → Process followups → Send emails
3. **Email**: `mailer.SendFeedbackRequest()` → SMTP connection → Email sent with feedback link
4. **User Interaction**: Email received → Click link → `feedback.html` loads → Fill form → Submit
5. **API Processing**: Router → Controller → Service → Repository → Database update
6. **Admin**: Login → JWT token → Authenticated API calls → View responses/Create followups

This creates a complete automated feedback collection system with proper separation of concerns, error handling, and scalability features.
