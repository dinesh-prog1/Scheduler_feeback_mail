# Comprehensive Code Audit & Bug Report

## Executive Summary
- ✅ **No critical compilation errors**
- ⚠️ **6 bugs found** (1 critical, 1 high, 4 medium)
- 🔒 **2 security concerns**
- ⚡ **4 performance issues**
- 📝 **Missing features and tests**

---

## 1. CRITICAL ISSUES

### 1.1 ⚠️ CRITICAL: Rate Limiter Memory Leak
**File**: [controller/handler.go](controller/handler.go) Line 56-62  
**Severity**: 🔴 CRITICAL for production  
**Issue**: Rate limiter map grows indefinitely. Empty IP entries are never deleted, only cleaned within the 1-minute window.

```go
// Current code (PROBLEMATIC):
if times, exists := h.rateLimiter[ip]; exists {
    var valid []time.Time
    for _, t := range times {
        if t.After(window) {
            valid = append(valid, t)
        }
    }
    h.rateLimiter[ip] = valid  // ❌ Never deletes empty entries
}
```

**Impact**: After 1 year of operation with 1000 unique IPs per day:
- Map will contain ~365,000 keys (one per unique IP that ever connected)
- Each entry takes ~100+ bytes in memory
- ~36+ MB wasted memory that's never cleaned

**Fix**:
```go
if times, exists := h.rateLimiter[ip]; exists {
    var valid []time.Time
    for _, t := range times {
        if t.After(window) {
            valid = append(valid, t)
        }
    }
    if len(valid) == 0 {
        delete(h.rateLimiter, ip)  // ✅ Free memory
    } else {
        h.rateLimiter[ip] = valid
    }
}
```

---

### 1.2 MISSING ERROR HANDLING: GetFeedbackResponses Service Filter
**File**: [repository/repository.go](repository/repository.go) Line 432-440  
**Severity**: 🟠 HIGH - Silent data corruption  
**Issue**: `GetFeedbackResponses()` accepts `service` parameter but ignores it completely.

```go
func (r *Repository) GetFeedbackResponses(ctx context.Context, service string) ([]models.FeedbackResponseRow, error) {
	q := `SELECT ... FROM feedback_responses`
    // ❌ NEVER uses the service parameter!
    // ❌ Returns ALL responses regardless of filter requested
}
```

**Current behavior**:
- Admin calls: `GetFeedbackResponses(ctx, "WhatsApp")`
- Backend returns: All feedback responses (WhatsApp, Punch, CompanyFeed, Payroll)
- Admin sees mixed data, can't filter by service

**Fix**:
```go
func (r *Repository) GetFeedbackResponses(ctx context.Context, service string) ([]models.FeedbackResponseRow, error) {
	// Build query with optional service filter
	q := `SELECT ... FROM feedback_responses`
	
	if service != "" {
		// Join with feedback_requests to filter by service
		q = `SELECT fr.id, fr.feedback_request_id, fr.created_at, 
		            ... FROM feedback_responses fr
		     JOIN feedback_requests req ON fr.feedback_request_id = req.id
		     WHERE req.service_name = $1`
		rows, err := r.db.QueryContext(ctx, q, service)
		// ... process rows
	} else {
		rows, err := r.db.QueryContext(ctx, q)
		// ... process all
	}
}
```

---

## 2. FUNCTIONAL BUGS

### 2.1 🟡 Scheduler Error Handling - Mail Marking Failures
**File**: [scheduler/scheduler.go](scheduler/scheduler.go) Line 85-95  
**Severity**: 🟡 MEDIUM - Mail could be sent twice  
**Issue**: If `MarkMailSent()` fails, error is logged but processing continues. Next scheduler run will send email again.

```go
if err := s.repo.MarkMailSent(ctx, p.ID, time.Now().UTC()); err != nil {
    log.Printf("MarkMailSent error for id %d: %v", p.ID, err)
    // ❌ Continues processing - email already sent but not marked!
}
```

**Scenario**:
1. Email sent successfully ✅
2. Database connection drops
3. `MarkMailSent()` fails with error
4. Logged and ignored
5. Next scheduler run (10 minutes later): Email sent AGAIN ❌

**Fix**:
```go
if err := s.repo.MarkMailSent(ctx, p.ID, time.Now().UTC()); err != nil {
    log.Printf("ERROR: Failed to mark mail sent for id %d: %v", p.ID, err)
    continue  // Skip this one, try next scheduled email
}
```

---

### 2.2 🟡 Service Validation - No Valid Service Names Check
**File**: [service/service.go](service/service.go) Line 60-65  
**Severity**: 🟡 MEDIUM - Invalid data in database  
**Issue**: `CreateFollowupSchedule()` accepts any non-empty service name. No validation against valid services.

```go
func (s *service) CreateFollowupSchedule(ctx context.Context, f *models.FollowupSchedule) (int, error) {
    // ✅ Validates CompanyID
    // ✅ Validates Frequency
    // ❌ MISSING: Validate ServiceName is one of: WhatsApp, Punch, CompanyFeed, Payroll
    if f.ServiceName == "" {
        return 0, fmt.Errorf("service name is required")
    }
    // What if ServiceName = "Twitter"? Accepted! ❌
}
```

**Impact**: Admin could create schedules for non-existent services, creating orphaned feedback requests.

**Fix**:
```go
validServices := map[string]bool{
    "WhatsApp": true,
    "Punch": true,
    "CompanyFeed": true,
    "Payroll": true,
}

if !validServices[f.ServiceName] {
    return 0, fmt.Errorf("invalid service: %s", f.ServiceName)
}
```

---

### 2.3 🟢 Feedback Form ID Parameter Consistency
**File**: [public/feedback.html](public/feedback.html) vs [repository/repository.go](repository/repository.go)  
**Severity**: 🟢 LOW - Works but confusing  
**Status**: ✅ Actually working correctly, but design is confusing

**Current (Working) Design**:
```javascript
// User visits: /feedback.html?fid=499
// Frontend calls: GET /feedback/499/items → Returns 4 items with ID 499
// Frontend submits: POST /feedback/499/multi-response → Marks ID 499 as responded
```

**Note**: The "4 services" logic in `GetPendingByCompany()` creates 4 rows but keeps the original ID. This works correctly for the form submission.

---

## 3. SECURITY ISSUES

### 3.1 Missing Input Validation on Service Names
**File**: Multiple endpoints  
**Severity**: 🟠 HIGH - Data corruption risk  
**Issue**: Admin endpoints accept service names without validating against allowed list.

**Example**: POST `/admin/followups` endpoint accepts ANY service name:
```go
// No validation - "BadService", "Hacker", "XYZ" all accepted
type FollowupSchedule struct {
    ServiceName string  // ❌ No enum or validation
}
```

**Fix**: Create constant for valid services:
```go
const (
    ServiceWhatsApp    = "WhatsApp"
    ServicePunch       = "Punch"
    ServiceCompanyFeed = "CompanyFeed"
    ServicePayroll     = "Payroll"
)

func isValidService(name string) bool {
    return name == ServiceWhatsApp ||
           name == ServicePunch ||
           name == ServiceCompanyFeed ||
           name == ServicePayroll
}
```

---

### 3.2 Missing CORS Headers
**File**: [router/router.go](router/router.go)  
**Severity**: 🟡 MEDIUM - Production deployment issue  
**Issue**: No CORS configuration. In production, cross-origin requests might be blocked.

**Example scenario**:
```
User visits: https://example.com (hosted elsewhere)
JavaScript tries: POST https://feedback-api.example.com/feedback/123/multi-response
Error: CORS policy blocked the request ❌
```

**Fix**:
```go
import "github.com/gin-contrib/cors"

func (r *Router) setupRoutes() {
    config := cors.DefaultConfig()
    config.AllowOrigins = []string{"https://example.com"}  // Restrict to your domain
    r.engine.Use(cors.New(config))
}
```

---

### 3.3 No Rate Limiting on Read Endpoints
**File**: [controller/feedback_controller.go](controller/feedback_controller.go)  
**Severity**: 🟡 MEDIUM - DoS vulnerability  
**Issue**: Rate limiting only applied to `SubmitMultiServiceFeedback()`. Other endpoints like `/feedback/{id}/items` are unprotected.

**Risk**:
```go
// Attacker can enumerate all feedback requests:
for i := 1; i <= 999999; i++ {
    GET /feedback/{i}/items  // No rate limit ❌
}
```

**Fix**: Apply rate limiting middleware to all public endpoints:
```go
r.GET("/feedback/:id/items", h.checkRateLimit(ip), h.GetFeedbackItems)
r.POST("/login", h.checkRateLimit(ip), h.Login)
```

---

## 4. PERFORMANCE ISSUES

### 4.1 🔴 Missing Database Indexes
**File**: Database schema  
**Severity**: 🔴 CRITICAL for large datasets  
**Issue**: Common query filters have no indexes.

**Current queries without indexes**:
```sql
-- Called by GetPendingByCompany - scans entire table
SELECT * FROM feedback_requests 
WHERE company_id = $1 AND response_received = false  -- ❌ No index

-- Called by GetResponses - scans entire table
SELECT * FROM feedback_requests 
WHERE response_received = true  -- ❌ No index

-- Called by scheduler
SELECT * FROM followup_schedules 
WHERE next_send_at <= $1 AND active = true  -- ❌ No index
```

**Performance impact**:
- With 10,000 records: Each query scans entire table (~50ms without index, ~1ms with index)
- With 100,000 records: ~500ms vs ~1ms - **500x slower!**

**Fix - Add indexes**:
```sql
CREATE INDEX idx_feedback_requests_company_id 
    ON feedback_requests(company_id);

CREATE INDEX idx_feedback_requests_response 
    ON feedback_requests(response_received);

CREATE INDEX idx_feedback_requests_company_response 
    ON feedback_requests(company_id, response_received);

CREATE INDEX idx_followup_schedules_active_next_send 
    ON followup_schedules(active, next_send_at);
```

**Estimated improvement**: 50-100x faster queries on large datasets

---

### 4.2 N+1 Query Problem in Scheduler
**File**: [scheduler/scheduler.go](scheduler/scheduler.go) Line 80-100  
**Severity**: 🟡 MEDIUM  
**Issue**: For each pending feedback request, makes a separate database query.

```go
pending, _ := s.repo.GetPendingFeedbackRequests(ctx)  // Gets 100 items
for _, p := range pending {
    c, _ := s.repo.GetCompanyByID(ctx, p.CompanyID)  // ❌ 100 separate queries!
    sendEmail(c)
}
```

**Performance impact**:
- 100 pending requests = 101 queries (1 to get pending + 100 for companies)
- With 10ms per query = 1 second wasted
- Could be 1 query if companies were fetched in batch

**Fix**:
```go
// Create new repository function
func (r *Repository) GetCompaniesByIDs(ctx context.Context, ids []int) (map[int]*Company, error) {
    q := `SELECT id, company_name, email FROM onboarded_companies WHERE id = ANY($1)`
    // Returns map[companyID]*Company - O(1) lookup
}

// In scheduler:
pending, _ := s.repo.GetPendingFeedbackRequests(ctx)
ids := extractCompanyIDs(pending)
companies, _ := s.repo.GetCompaniesByIDs(ctx, ids)  // ✅ 1 query instead of 100

for _, p := range pending {
    c := companies[p.CompanyID]  // O(1) lookup
    sendEmail(c)
}
```

---

### 4.3 Connection Pool Configuration
**File**: [main.go](main.go)  
**Status**: ✅ **GOOD** - Properly configured

```go
db.SetMaxOpenConns(20)      // ✅ Limits connections
db.SetMaxIdleConns(5)       // ✅ Reuses connections
db.SetConnMaxLifetime(30 * time.Minute)  // ✅ Refreshes stale connections
```

---

### 4.4 Scheduler Frequency Might Be Too Aggressive
**File**: [main.go](main.go)  
**Issue**: Scheduler runs every 10 minutes. With many companies, this could overload the email system.

```go
scheduler.Start(10 * time.Minute)  // Runs every 10 minutes
```

**Calculation**: If sending 1000 emails per run, that's 6000 emails/hour. Most SMTP services have rate limits (e.g., 300/hour).

**Recommendation**: Increase interval to 30-60 minutes or implement email queue with worker pool.

---

## 5. CODE QUALITY & MAINTAINABILITY ISSUES

### 5.1 Insufficient Error Messages
**File**: Multiple endpoints  
**Severity**: 🟢 LOW  
**Issue**: Error messages are generic and don't help with debugging.

```go
// Current (Bad):
if err != nil {
    return nil, fmt.Errorf("failed to update feedback")  // ❌ What failed?
}

// Better:
if err != nil {
    return nil, fmt.Errorf("failed to update feedback request id=%d: %w", id, err)
}
```

---

### 5.2 No Logging of Successful Operations
**File**: [scheduler/scheduler.go](scheduler/scheduler.go)  
**Severity**: 🟢 LOW  
**Issue**: Only errors are logged. Success is silent, making debugging harder.

```go
// Add success logs:
if err := sendEmail(c.Email, body); err != nil {
    log.Printf("ERROR: Failed to send email to %s: %v", c.Email, err)
} else {
    log.Printf("INFO: Email sent to %s for feedback request id=%d", c.Email, p.ID)  // ✅ Add this
}
```

---

### 5.3 Hardcoded Configuration Values
**File**: [scheduler/scheduler.go](scheduler/scheduler.go)  
**Severity**: 🟡 MEDIUM  
**Issue**: Magic numbers scattered throughout code.

```go
// Hardcoded values:
30 * time.Day          // 30-day delay for new companies
1 * time.Minute        // Test mode interval
10 * time.Minute       // Scheduler interval
20                     // Rate limit threshold
```

**Fix**: Move to config or constants:
```go
const (
    NewCompanyDelayDays = 30
    TestModeIntervalMinutes = 1
    SchedulerIntervalMinutes = 10
    RateLimitPerMinute = 20
)
```

---

### 5.4 Missing Comments on Complex Logic
**File**: [repository/repository.go](repository/repository.go) Line 120-170  
**Severity**: 🟢 LOW  
**Issue**: `GetPendingByCompany()` is complex but lacks explanation.

```go
// Current: No comment explaining the CROSS JOIN logic
SELECT ... FROM base
CROSS JOIN (VALUES (...)) AS v(service)

// Should have:
// This query handles a legacy data issue where feedback_requests were created
// with service_name='General'. We need to expand one "General" request to 4
// separate service rows for the feedback form to display all 4 rating fields.
// The CROSS JOIN creates 4 rows (one per service) from a single database record.
```

---

## 6. MISSING FEATURES

### 6.1 No Retry Logic for Failed Emails
**Severity**: 🟡 MEDIUM  
**Issue**: If email sending fails once, the feedback request is lost forever (unless manually fixed).

**Current behavior**:
```go
if err := sendEmail(...); err != nil {
    log.Printf("ERROR: %v", err)
    // ❌ Email lost, no retry, no notification
}
```

**Scenario**: Network hiccup when sending → Email not sent → User never receives request

**Fix**: Add retry mechanism:
```sql
-- Add to feedback_requests table:
ALTER TABLE feedback_requests ADD COLUMN retry_count INT DEFAULT 0;

-- In scheduler:
if err := sendEmail(...); err != nil {
    if retryCount < 3 {
        UPDATE feedback_requests SET retry_count = retry_count + 1
        -- Will retry on next scheduler run
    } else {
        log.Printf("ALERT: Email failed after 3 retries for id=%d", p.ID)
        -- Send admin notification or mark as stuck
    }
}
```

---

### 6.2 No Email Delivery Verification
**Severity**: 🟡 MEDIUM  
**Issue**: No way to know if emails were actually delivered or bounced.

**Problems**:
- Invalid email addresses → Never get feedback → Stuck in pending forever
- Bounced emails → Wasted scheduler cycles
- No visibility into email delivery status

**Fix**: Implement bounce handling:
```go
// Track email delivery status
type FeedbackRequest struct {
    ...
    EmailStatus string  // "pending" → "sent" → "delivered" or "bounced"
    BouncedAt   *time.Time
}

// Remove bounced emails from future sends
SELECT * FROM feedback_requests 
WHERE email_status != 'bounced' AND response_received = false
```

---

### 6.3 No Unsubscribe Link
**Severity**: 🟡 MEDIUM  
**Issue**: Professional emails should include unsubscribe link (CAN-SPAM compliance).

**Fix**:
```go
// In email body:
body += fmt.Sprintf(`
<p><a href="https://example.com/feedback/unsubscribe/%d">Unsubscribe from feedback</a></p>
`, feedbackID)

// New endpoint:
router.GET("/feedback/unsubscribe/:id", h.UnsubscribeFeedback)
```

---

### 6.4 No Feedback Request Status Tracking
**Severity**: 🟢 LOW  
**Issue**: Can't see why a feedback request is pending (email sent? bounced? not yet scheduled?).

**Fix**: Add detailed status:
```sql
-- Replace response_received boolean with status column:
ALTER TABLE feedback_requests ADD COLUMN status VARCHAR(50) DEFAULT 'scheduled';
-- Values: 'scheduled', 'email_pending', 'email_sent', 'email_bounced', 'submitted', 'expired'
```

---

## 7. TESTING & DOCUMENTATION GAPS

### 7.1 No Unit Tests
**Status**: ❌ **CRITICAL GAP**  
**Severity**: 🔴 CRITICAL for maintenance  

**Missing tests**:
- `service_test.go` - Test business logic (validation, scheduling)
- `repository_test.go` - Test database operations
- `handler_test.go` - Test HTTP endpoints
- `scheduler_test.go` - Test background job logic

**Example missing test**:
```go
// Should test: What happens if company email is empty?
func TestCreateFollowupSchedule_EmptyEmail(t *testing.T) {
    // Currently no test for this ❌
}

// Should test: Rate limiter cleanup
func TestCheckRateLimit_CleansOldEntries(t *testing.T) {
    // Currently no test ❌
}
```

**Impact**: Changes break unexpectedly, bugs not caught until production.

---

### 7.2 No Integration Tests
**Status**: ❌ **CRITICAL GAP**  

**Missing end-to-end tests**:
- Feedback flow: Company onboarded → Email sent → Form submitted → Response stored
- Scheduler: Schedule created → Email sent at correct time
- Auth flow: Login → Token generated → Can access admin endpoints

**Example scenario not tested**:
```
1. Create company
2. Create feedback schedule
3. Wait for scheduler to send email
4. User submits feedback
5. Verify response stored in database

Currently: No automated test for this entire flow ❌
```

---

### 7.3 No API Documentation
**Status**: ❌ **MISSING**  

**Needed**: OpenAPI/Swagger documentation with examples:

```yaml
GET /feedback/{id}/items:
  description: Get feedback items for form display
  parameters:
    - id: Feedback request ID (integer)
  responses:
    200:
      description: Array of 4 feedback items (one per service)
      schema:
        type: array
        items:
          $ref: '#/components/schemas/FeedbackRequest'
    404:
      description: Feedback request not found
      schema:
        type: object
        properties:
          error: string
  example:
    GET /feedback/499/items
    Response: [
      {id: 499, service: "WhatsApp", company_id: 1, ...},
      {id: 499, service: "Punch", company_id: 1, ...},
      ...
    ]
```

---

### 7.4 No Database Schema Documentation
**Status**: ❌ **MISSING**  

**Needed**: ER diagram and schema documentation:
```
onboarded_companies
├── id (PK)
├── company_name
├── email
└── onboarded_at

feedback_requests  
├── id (PK)
├── company_id (FK → onboarded_companies)
├── feedback_type (INITIAL|FOLLOWUP)
├── service_name (WhatsApp|Punch|CompanyFeed|Payroll)
├── scheduled_at
├── mail_sent
├── response_received (false = pending, true = completed)
└── response_at

feedback_responses
├── id (PK)
├── feedback_request_id (FK → feedback_requests)
├── whatsapp_rating, punch_rating, feed_rating, payroll_rating
├── whatsapp_comment, punch_comment, feed_comment, payroll_comment
└── created_at

followup_schedules
├── id (PK)
├── company_id (FK → onboarded_companies)
├── frequency (DAILY|WEEKLY|MONTHLY|YEARLY)
├── interval_value
├── active
├── next_send_at
└── last_sent_at

admins
├── id (PK)
├── email (UNIQUE)
├── password_hash
├── role
└── is_active
```

---

---

## 8. PRIORITY FIX ROADMAP

### 🔴 **CRITICAL - Fix Immediately (Blocks Production)**

1. **Rate Limiter Memory Leak** [controller/handler.go](controller/handler.go)
   - Impact: Memory grows unboundedly
   - Fix time: 15 minutes
   - Code change: 5 lines

2. **Missing Database Indexes** [database schema]
   - Impact: 50-500x slower queries with large datasets
   - Fix time: 10 minutes
   - Code change: 4 SQL CREATE INDEX statements

3. **Missing Service Name Validation** [service/service.go](service/service.go)
   - Impact: Invalid data in database
   - Fix time: 20 minutes
   - Code change: 10 lines

### 🟠 **HIGH - Fix This Week**

4. **GetFeedbackResponses Ignores Service Filter** [repository/repository.go](repository/repository.go)
   - Impact: Admin can't filter feedback by service
   - Fix time: 30 minutes
   - Code change: 15 lines

5. **Scheduler Error Handling** [scheduler/scheduler.go](scheduler/scheduler.go)
   - Impact: Duplicate emails possible
   - Fix time: 20 minutes
   - Code change: 5 lines

6. **N+1 Query in Scheduler** [scheduler/scheduler.go](scheduler/scheduler.go)
   - Impact: Slow email sending for many companies
   - Fix time: 45 minutes
   - Code change: Create new repo function + update scheduler loop

7. **Rate Limiting on All Endpoints** [router/router.go](router/router.go)
   - Impact: Vulnerability to enumeration attacks
   - Fix time: 20 minutes
   - Code change: Add rate limit middleware

8. **Add CORS Configuration** [router/router.go](router/router.go)
   - Impact: Production deployment failures
   - Fix time: 15 minutes
   - Code change: 10 lines

### 🟡 **MEDIUM - Fix This Month**

9. **Add Unit Tests** 
   - Impact: Reduces regression bugs
   - Estimated effort: 8-12 hours
   - Coverage needed: Service, Repository, Handler layers

10. **Implement Email Retry Logic**
    - Impact: Failed emails recovered automatically
    - Fix time: 2-3 hours
    - Code change: Add retry_count column, update scheduler

11. **Improve Error Messages**
    - Impact: Better debugging and user experience
    - Fix time: 2-3 hours
    - Code change: Update 10+ error returns

12. **Add Success Logging**
    - Impact: Better monitoring
    - Fix time: 1 hour
    - Code change: Add log.Printf calls

### 🟢 **LOW - Fix Next Quarter**

13. **Add API Documentation (Swagger)**
    - Impact: Easier API integration
    - Effort: 4-6 hours

14. **Add Integration Tests**
    - Impact: Catch flow bugs early
    - Effort: 12-16 hours

15. **Add Email Bounce Handling**
    - Impact: Remove invalid emails from future sends
    - Effort: 4-6 hours

16. **Add Unsubscribe Link**
    - Impact: CAN-SPAM compliance
    - Effort: 1-2 hours

17. **Improve Feedback Status Tracking**
    - Impact: Better visibility into pending items
    - Effort: 3-4 hours

---

## 9. SUMMARY & RECOMMENDATIONS

### Current State
✅ **Application is functionally working** for the core feedback flow:
- Feedback form displays 4 services correctly
- Users can submit ratings
- Scheduler sends emails on schedule
- Admin panel works

❌ **But needs critical fixes before production deployment**:
- Memory leak in rate limiter
- Missing database indexes (will be slow at scale)
- Data integrity issues (invalid service names accepted)
- Missing security controls (no CORS, rate limiting gaps)

### Estimated Total Effort to Production-Ready
- **Critical fixes**: 1-2 hours
- **High priority fixes**: 3-4 hours
- **Medium priority (unit tests)**: 10-15 hours
- **Documentation**: 4-6 hours

**Total: 18-27 hours** to bring to production-ready status

### Recommended Immediate Actions (Next 2 Hours)
1. ✅ Fix rate limiter memory leak
2. ✅ Add database indexes
3. ✅ Add service name validation
4. ✅ Fix GetFeedbackResponses service filter
5. ✅ Fix scheduler error handling

### Technical Debt Assessment
**Debt Level**: 🟠 **MODERATE**
- Code is well-structured (clean architecture)
- Main gaps are in error handling and testing
- Not a rewrite candidate; incremental improvements sufficient

### Team Onboarding Recommendations
1. Read [FLOW_DOCUMENTATION.md](FLOW_DOCUMENTATION.md) for architecture
2. Read this audit for known issues
3. Set up unit test framework before making changes
4. Use provided database schema documentation above

---

## Appendix: Critical Code Snippets for Fixes

### Fix 1: Rate Limiter Memory Leak
**File**: [controller/handler.go](controller/handler.go) Line 56-62

```go
// BEFORE (WRONG):
if times, exists := h.rateLimiter[ip]; exists {
    var valid []time.Time
    for _, t := range times {
        if t.After(window) {
            valid = append(valid, t)
        }
    }
    h.rateLimiter[ip] = valid  // ❌ Never deletes empty entries
}

// AFTER (CORRECT):
if times, exists := h.rateLimiter[ip]; exists {
    var valid []time.Time
    for _, t := range times {
        if t.After(window) {
            valid = append(valid, t)
        }
    }
    if len(valid) == 0 {
        delete(h.rateLimiter, ip)  // ✅ Free memory
    } else {
        h.rateLimiter[ip] = valid
    }
}
```

### Fix 2: Add Database Indexes
**File**: Database migrations

```sql
-- Create index file: db/migration_add_performance_indexes.sql

CREATE INDEX IF NOT EXISTS idx_feedback_requests_company_id 
    ON feedback_requests(company_id);

CREATE INDEX IF NOT EXISTS idx_feedback_requests_response 
    ON feedback_requests(response_received);

CREATE INDEX IF NOT EXISTS idx_feedback_requests_company_response 
    ON feedback_requests(company_id, response_received);

CREATE INDEX IF NOT EXISTS idx_followup_schedules_active 
    ON followup_schedules(active);

CREATE INDEX IF NOT EXISTS idx_followup_schedules_next_send 
    ON followup_schedules(next_send_at);
```

### Fix 3: Service Name Validation
**File**: [service/service.go](service/service.go) Line 47-65

Add before `CreateFollowupSchedule()`:
```go
var validServices = map[string]bool{
    "WhatsApp": true,
    "Punch": true,
    "CompanyFeed": true,
    "Payroll": true,
}

// Then in CreateFollowupSchedule():
if !validServices[f.ServiceName] {
    return 0, fmt.Errorf("invalid service: %s (must be WhatsApp, Punch, CompanyFeed, or Payroll)", f.ServiceName)
}
```
