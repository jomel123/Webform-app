package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jomel/webform/internal/domain"
	"github.com/jomel/webform/internal/platform/crypto"
	"github.com/jomel/webform/internal/repository"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) PoolStats() repository.PoolStats {
	st := s.pool.Stat()
	return repository.PoolStats{
		TotalConns: st.TotalConns(),
		IdleConns:  st.IdleConns(),
		Acquired:   st.AcquiredConns(),
	}
}

func (s *Store) GetAccountByID(ctx context.Context, id uuid.UUID) (*domain.Account, error) {
	var a domain.Account
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, status, created_at, updated_at FROM accounts WHERE id = $1`, id,
	).Scan(&a.ID, &a.Name, &a.Status, &a.CreatedAt, &a.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) GetAccountByAPIKey(ctx context.Context, rawKey string) (*domain.Account, error) {
	digest := crypto.LookupDigest(rawKey)
	prefix := crypto.KeyPrefix(rawKey)

	var keyID uuid.UUID
	var accountID uuid.UUID
	var keyHash string
	err := s.pool.QueryRow(ctx, `
		SELECT id, account_id, key_hash
		FROM api_keys
		WHERE lookup_digest = $1 AND key_prefix = $2 AND revoked_at IS NULL
	`, digest, prefix).Scan(&keyID, &accountID, &keyHash)
	if err == pgx.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if !crypto.VerifyAPIKey(rawKey, keyHash) {
		return nil, domain.ErrNotFound
	}

	_, _ = s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, keyID)

	account, err := s.GetAccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if account.Status != domain.AccountStatusActive {
		return nil, domain.ErrUnauthorized
	}
	return account, nil
}

func (s *Store) CreateForm(ctx context.Context, accountID uuid.UUID, name string, def domain.FormDefinition) (*domain.Form, error) {
	defJSON, err := json.Marshal(def)
	if err != nil {
		return nil, err
	}

	var f domain.Form
	err = s.pool.QueryRow(ctx, `
		INSERT INTO forms (account_id, name, draft_definition)
		VALUES ($1, $2, $3)
		RETURNING id, account_id, name, status, draft_definition, published_version_id, created_at, updated_at
	`, accountID, name, defJSON).Scan(
		&f.ID, &f.AccountID, &f.Name, &f.Status, &defJSON, &f.PublishedVersionID, &f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(defJSON, &f.DraftDefinition); err != nil {
		return nil, err
	}
	return &f, nil
}

func (s *Store) GetForm(ctx context.Context, formID, accountID uuid.UUID) (*domain.Form, error) {
	var f domain.Form
	var defJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, account_id, name, status, draft_definition, published_version_id, created_at, updated_at
		FROM forms WHERE id = $1 AND account_id = $2
	`, formID, accountID).Scan(
		&f.ID, &f.AccountID, &f.Name, &f.Status, &defJSON, &f.PublishedVersionID, &f.CreatedAt, &f.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(defJSON, &f.DraftDefinition); err != nil {
		return nil, err
	}
	return &f, nil
}

func (s *Store) UpdateFormDraft(ctx context.Context, formID, accountID uuid.UUID, name string, def domain.FormDefinition) (*domain.Form, error) {
	defJSON, err := json.Marshal(def)
	if err != nil {
		return nil, err
	}

	var f domain.Form
	err = s.pool.QueryRow(ctx, `
		UPDATE forms SET name = $3, draft_definition = $4, updated_at = now()
		WHERE id = $1 AND account_id = $2 AND status != 'archived'
		RETURNING id, account_id, name, status, draft_definition, published_version_id, created_at, updated_at
	`, formID, accountID, name, defJSON).Scan(
		&f.ID, &f.AccountID, &f.Name, &f.Status, &defJSON, &f.PublishedVersionID, &f.CreatedAt, &f.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(defJSON, &f.DraftDefinition); err != nil {
		return nil, err
	}
	return &f, nil
}

func (s *Store) PublishForm(ctx context.Context, formID, accountID uuid.UUID) (*domain.FormVersion, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var defJSON []byte
	var status string
	err = tx.QueryRow(ctx, `
		SELECT draft_definition, status FROM forms WHERE id = $1 AND account_id = $2 FOR UPDATE
	`, formID, accountID).Scan(&defJSON, &status)
	if err == pgx.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	var nextVersion int
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(version_number), 0) + 1 FROM form_versions WHERE form_id = $1
	`, formID).Scan(&nextVersion)
	if err != nil {
		return nil, err
	}

	var version domain.FormVersion
	err = tx.QueryRow(ctx, `
		INSERT INTO form_versions (form_id, version_number, definition, published_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id, form_id, version_number, definition, published_at
	`, formID, nextVersion, defJSON, accountID).Scan(
		&version.ID, &version.FormID, &version.VersionNumber, &defJSON, &version.PublishedAt,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(defJSON, &version.Definition); err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx, `
		UPDATE forms SET status = 'published', published_version_id = $2, updated_at = now()
		WHERE id = $1
	`, formID, version.ID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &version, nil
}

func (s *Store) ListFormVersions(ctx context.Context, formID, accountID uuid.UUID) ([]domain.FormVersion, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT fv.id, fv.form_id, fv.version_number, fv.definition, fv.published_at
		FROM form_versions fv
		JOIN forms f ON f.id = fv.form_id
		WHERE fv.form_id = $1 AND f.account_id = $2
		ORDER BY fv.version_number DESC
	`, formID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []domain.FormVersion
	for rows.Next() {
		var v domain.FormVersion
		var defJSON []byte
		if err := rows.Scan(&v.ID, &v.FormID, &v.VersionNumber, &defJSON, &v.PublishedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(defJSON, &v.Definition); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

func (s *Store) GetPublishedForm(ctx context.Context, formID uuid.UUID) (*domain.FormVersion, uuid.UUID, error) {
	var version domain.FormVersion
	var defJSON []byte
	var accountID uuid.UUID

	err := s.pool.QueryRow(ctx, `
		SELECT fv.id, fv.form_id, fv.version_number, fv.definition, fv.published_at, f.account_id
		FROM forms f
		JOIN form_versions fv ON f.published_version_id = fv.id
		WHERE f.id = $1 AND f.status = 'published'
	`, formID).Scan(
		&version.ID, &version.FormID, &version.VersionNumber, &defJSON, &version.PublishedAt, &accountID,
	)
	if err == pgx.ErrNoRows {
		return nil, uuid.Nil, domain.ErrFormNotPublished
	}
	if err != nil {
		return nil, uuid.Nil, err
	}
	if err := json.Unmarshal(defJSON, &version.Definition); err != nil {
		return nil, uuid.Nil, err
	}
	return &version, accountID, nil
}

func (s *Store) GetFormVersion(ctx context.Context, versionID uuid.UUID) (*domain.FormVersion, error) {
	var version domain.FormVersion
	var defJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, form_id, version_number, definition, published_at
		FROM form_versions WHERE id = $1
	`, versionID).Scan(&version.ID, &version.FormID, &version.VersionNumber, &defJSON, &version.PublishedAt)
	if err == pgx.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(defJSON, &version.Definition); err != nil {
		return nil, err
	}
	return &version, nil
}

func (s *Store) CreateSubmission(ctx context.Context, sub domain.Submission) (*domain.Submission, error) {
	dataJSON, err := json.Marshal(sub.Data)
	if err != nil {
		return nil, err
	}

	var idempotencyKey *string
	if sub.IdempotencyKey != "" {
		idempotencyKey = &sub.IdempotencyKey
	}

	var clientIP *string
	if sub.ClientIP != "" {
		clientIP = &sub.ClientIP
	}

	var userAgent *string
	if sub.UserAgent != "" {
		userAgent = &sub.UserAgent
	}

	var created domain.Submission
	var outData []byte
	err = s.pool.QueryRow(ctx, `
		INSERT INTO submissions (account_id, form_id, form_version_id, data, client_ip, user_agent, idempotency_key)
		VALUES ($1, $2, $3, $4, $5::inet, $6, $7)
		ON CONFLICT (form_id, idempotency_key) DO NOTHING
		RETURNING id, account_id, form_id, form_version_id, data,
		          COALESCE(host(client_ip)::text, ''), COALESCE(user_agent, ''),
		          COALESCE(idempotency_key, ''), created_at
	`, sub.AccountID, sub.FormID, sub.FormVersionID, dataJSON, clientIP, userAgent, idempotencyKey).Scan(
		&created.ID, &created.AccountID, &created.FormID, &created.FormVersionID,
		&outData, &created.ClientIP, &created.UserAgent, &created.IdempotencyKey, &created.CreatedAt,
	)
	if err == pgx.ErrNoRows {
		if idempotencyKey != nil {
			return s.getSubmissionByIdempotency(ctx, sub.FormID, *idempotencyKey)
		}
		return nil, domain.ErrDuplicateSubmit
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(outData, &created.Data); err != nil {
		return nil, err
	}
	return &created, nil
}

func (s *Store) getSubmissionByIdempotency(ctx context.Context, formID uuid.UUID, key string) (*domain.Submission, error) {
	var sub domain.Submission
	var dataJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, account_id, form_id, form_version_id, data,
		       COALESCE(host(client_ip)::text, ''), COALESCE(user_agent, ''),
		       COALESCE(idempotency_key, ''), created_at
		FROM submissions WHERE form_id = $1 AND idempotency_key = $2
	`, formID, key).Scan(
		&sub.ID, &sub.AccountID, &sub.FormID, &sub.FormVersionID,
		&dataJSON, &sub.ClientIP, &sub.UserAgent, &sub.IdempotencyKey, &sub.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(dataJSON, &sub.Data); err != nil {
		return nil, err
	}
	return &sub, nil
}

func (s *Store) ListSubmissions(ctx context.Context, filter domain.SubmissionFilter) (*domain.SubmissionPage, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 || filter.PageSize > 100 {
		filter.PageSize = 20
	}
	offset := (filter.Page - 1) * filter.PageSize

	where := `WHERE form_id = $1 AND account_id = $2`
	args := []any{filter.FormID, filter.AccountID}
	argN := 3

	if filter.Field != "" && filter.Value != "" {
		where += fmt.Sprintf(` AND data->>$%d = $%d`, argN, argN+1)
		args = append(args, filter.Field, filter.Value)
		argN += 2
	}

	var total int
	countQuery := `SELECT COUNT(*) FROM submissions ` + where
	if err := s.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, err
	}

	query := fmt.Sprintf(`
		SELECT id, account_id, form_id, form_version_id, data,
		       COALESCE(host(client_ip)::text, ''), COALESCE(user_agent, ''),
		       COALESCE(idempotency_key, ''), created_at
		FROM submissions %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, argN, argN+1)
	args = append(args, filter.PageSize, offset)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []domain.Submission
	for rows.Next() {
		var sub domain.Submission
		var dataJSON []byte
		if err := rows.Scan(
			&sub.ID, &sub.AccountID, &sub.FormID, &sub.FormVersionID,
			&dataJSON, &sub.ClientIP, &sub.UserAgent, &sub.IdempotencyKey, &sub.CreatedAt,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(dataJSON, &sub.Data); err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}

	return &domain.SubmissionPage{
		Submissions: subs,
		Total:       total,
		Page:        filter.Page,
		PageSize:    filter.PageSize,
	}, nil
}

func (s *Store) CountSubmissionsByVersion(ctx context.Context, versionID uuid.UUID) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM submissions WHERE form_version_id = $1`, versionID).Scan(&count)
	return count, err
}

func (s *Store) CreateAuditLog(ctx context.Context, entry domain.AuditLog) error {
	metaJSON, err := json.Marshal(entry.Metadata)
	if err != nil {
		return err
	}

	var ip *string
	if entry.IPAddress != "" {
		ip = &entry.IPAddress
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (account_id, actor_id, action, resource, resource_id, metadata, ip_address)
		VALUES ($1, $2, $3, $4, $5, $6, $7::inet)
	`, entry.AccountID, entry.ActorID, entry.Action, entry.Resource, entry.ResourceID, metaJSON, ip)
	return err
}

func (s *Store) ListAuditLogs(ctx context.Context, accountID uuid.UUID, limit int) ([]domain.AuditLog, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, account_id, actor_id, action, resource, resource_id, metadata,
		       COALESCE(host(ip_address)::text, ''), created_at
		FROM audit_logs
		WHERE account_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []domain.AuditLog
	for rows.Next() {
		var log domain.AuditLog
		var metaJSON []byte
		if err := rows.Scan(
			&log.ID, &log.AccountID, &log.ActorID, &log.Action, &log.Resource,
			&log.ResourceID, &metaJSON, &log.IPAddress, &log.CreatedAt,
		); err != nil {
			return nil, err
		}
		if len(metaJSON) > 0 {
			_ = json.Unmarshal(metaJSON, &log.Metadata)
		}
		logs = append(logs, log)
	}
	return logs, rows.Err()
}

func (s *Store) WaitForDB(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := s.pool.Ping(ctx); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("database not ready within %v", timeout)
}
