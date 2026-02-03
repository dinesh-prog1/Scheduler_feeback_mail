-- Fix followup_schedules service_name from 'General' to proper service names
-- This updates old schedules that were created with the default 'General' value

-- First, identify and delete old 'General' schedules for companies that already have proper per-service schedules
DELETE FROM followup_schedules
WHERE service_name = 'General'
  AND company_id IN (
    SELECT DISTINCT company_id 
    FROM followup_schedules 
    WHERE service_name != 'General'
  );

-- For companies that ONLY have 'General' schedules, convert them to proper services
-- by creating 4 schedules per company (one for each service)
INSERT INTO followup_schedules (company_id, frequency, interval_value, last_sent_at, next_send_at, active, created_at, service_name)
SELECT 
  fs.company_id,
  fs.frequency,
  fs.interval_value,
  fs.last_sent_at,
  fs.next_send_at,
  fs.active,
  fs.created_at,
  v.service
FROM followup_schedules fs
CROSS JOIN (VALUES ('WhatsApp'),('CompanyFeed'),('Punch'),('Payroll')) AS v(service)
WHERE fs.service_name = 'General'
  AND NOT EXISTS (
    SELECT 1 
    FROM followup_schedules fs2 
    WHERE fs2.company_id = fs.company_id 
      AND fs2.service_name = v.service
  )
ON CONFLICT DO NOTHING;

-- Finally, delete any remaining 'General' schedules
DELETE FROM followup_schedules WHERE service_name = 'General';
