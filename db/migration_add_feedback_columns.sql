-- Add missing columns used by repository queries
ALTER TABLE feedback_requests ADD COLUMN IF NOT EXISTS rating integer;
ALTER TABLE feedback_requests ADD COLUMN IF NOT EXISTS response_text text;
ALTER TABLE feedback_requests ADD COLUMN IF NOT EXISTS response_at timestamp with time zone;
