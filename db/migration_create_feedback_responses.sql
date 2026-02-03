-- Create feedback_responses table to store submitted feedback
CREATE TABLE IF NOT EXISTS feedback_responses (
    id SERIAL PRIMARY KEY,
    feedback_request_id INTEGER NOT NULL REFERENCES feedback_requests(id) ON DELETE CASCADE,
    rating INTEGER NOT NULL,
    response_text TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
