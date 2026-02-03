-- Seed test companies for feedback requests
INSERT INTO onboarded_companies (company_name, email, onboarded_at) 
VALUES 
    ('Acme Corp', 'contact@acmecorp.com', NOW() - INTERVAL '35 days'),
    ('Tech Startup Inc', 'hello@techstartup.io', NOW() - INTERVAL '40 days'),
    ('Global Solutions Ltd', 'support@globalsolutions.com', NOW() - INTERVAL '31 days');
