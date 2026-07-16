CREATE INDEX idx_submissions_form_created ON submissions(form_id, created_at DESC);
CREATE INDEX idx_submissions_version ON submissions(form_version_id);
CREATE INDEX idx_submissions_account ON submissions(account_id);
CREATE INDEX idx_submissions_data ON submissions USING GIN (data);
