-- Fix service_name column - distribute feedback requests across all 4 services
-- This assigns each feedback request to one of the 4 services in a round-robin fashion

WITH RankedFeedback AS (
  SELECT 
    id,
    ROW_NUMBER() OVER (PARTITION BY company_id ORDER BY id) as rn
  FROM feedback_requests
  WHERE service_name = 'General'
)
UPDATE feedback_requests
SET service_name = CASE
  WHEN (SELECT rn FROM RankedFeedback WHERE RankedFeedback.id = feedback_requests.id) % 4 = 1 THEN 'WhatsApp'
  WHEN (SELECT rn FROM RankedFeedback WHERE RankedFeedback.id = feedback_requests.id) % 4 = 2 THEN 'Punch'
  WHEN (SELECT rn FROM RankedFeedback WHERE RankedFeedback.id = feedback_requests.id) % 4 = 3 THEN 'CompanyFeed'
  ELSE 'Payroll'
END
WHERE service_name = 'General';
