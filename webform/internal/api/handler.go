package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/jomel/webform/internal/domain"
	"github.com/jomel/webform/internal/repository"
	"github.com/jomel/webform/internal/service"
)

type Handler struct {
	forms       *service.FormService
	submissions *service.SubmissionService
	audit       *service.AuditService
	store       repository.Store
}

func NewHandler(forms *service.FormService, submissions *service.SubmissionService, audit *service.AuditService, store repository.Store) *Handler {
	return &Handler{forms: forms, submissions: submissions, audit: audit, store: store}
}

type createFormRequest struct {
	Name       string                `json:"name"`
	Definition domain.FormDefinition `json:"definition"`
}

type updateFormRequest struct {
	Name       string                `json:"name"`
	Definition domain.FormDefinition `json:"definition"`
}

func (h *Handler) CreateForm(w http.ResponseWriter, r *http.Request) {
	account := accountFromContext(r.Context())

	var req createFormRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	form, err := h.forms.Create(r.Context(), account.ID, req.Name, req.Definition, clientIP(r))
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, form)
}

func (h *Handler) GetForm(w http.ResponseWriter, r *http.Request) {
	account := accountFromContext(r.Context())
	formID, err := uuid.Parse(chi.URLParam(r, "formID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid form ID")
		return
	}

	form, err := h.forms.Get(r.Context(), formID, account.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, form)
}

func (h *Handler) UpdateForm(w http.ResponseWriter, r *http.Request) {
	account := accountFromContext(r.Context())
	formID, err := uuid.Parse(chi.URLParam(r, "formID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid form ID")
		return
	}

	var req updateFormRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	form, err := h.forms.UpdateDraft(r.Context(), formID, account.ID, req.Name, req.Definition, clientIP(r))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, form)
}

func (h *Handler) PublishForm(w http.ResponseWriter, r *http.Request) {
	account := accountFromContext(r.Context())
	formID, err := uuid.Parse(chi.URLParam(r, "formID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid form ID")
		return
	}

	version, err := h.forms.Publish(r.Context(), formID, account.ID, clientIP(r))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, version)
}

func (h *Handler) ListFormVersions(w http.ResponseWriter, r *http.Request) {
	account := accountFromContext(r.Context())
	formID, err := uuid.Parse(chi.URLParam(r, "formID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid form ID")
		return
	}

	versions, err := h.forms.ListVersions(r.Context(), formID, account.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if versions == nil {
		versions = []domain.FormVersion{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

func (h *Handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	account := accountFromContext(r.Context())
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil {
			limit = n
		}
	}

	logs, err := h.audit.List(r.Context(), account.ID, limit)
	if err != nil {
		writeInternal(w, err)
		return
	}
	if logs == nil {
		logs = []domain.AuditLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"audit_logs": logs})
}

func (h *Handler) ListSubmissions(w http.ResponseWriter, r *http.Request) {
	account := accountFromContext(r.Context())
	formID, err := uuid.Parse(chi.URLParam(r, "formID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid form ID")
		return
	}

	q := r.URL.Query()
	page, pageSize := parsePagination(q.Get("page"), q.Get("page_size"))

	pageResult, err := h.submissions.List(r.Context(), domain.SubmissionFilter{
		FormID:    formID,
		AccountID: account.ID,
		Page:      page,
		PageSize:  pageSize,
		Field:     q.Get("field"),
		Value:     q.Get("value"),
	})
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pageResult)
}

func (h *Handler) ExportSubmissions(w http.ResponseWriter, r *http.Request) {
	account := accountFromContext(r.Context())
	formID, err := uuid.Parse(chi.URLParam(r, "formID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid form ID")
		return
	}

	pageResult, err := h.submissions.List(r.Context(), domain.SubmissionFilter{
		FormID:    formID,
		AccountID: account.ID,
		Page:      1,
		PageSize:  10000,
	})
	if err != nil {
		writeInternal(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=submissions.csv")
	w.WriteHeader(http.StatusOK)

	if len(pageResult.Submissions) == 0 {
		return
	}

	keys := make(map[string]struct{})
	for _, sub := range pageResult.Submissions {
		for k := range sub.Data {
			keys[k] = struct{}{}
		}
	}

	header := []string{"id", "form_version_id", "created_at"}
	for k := range keys {
		header = append(header, k)
	}
	writeCSVRow(w, header)

	for _, sub := range pageResult.Submissions {
		row := []string{sub.ID.String(), sub.FormVersionID.String(), sub.CreatedAt.Format(time.RFC3339)}
		for _, k := range header[3:] {
			if v, ok := sub.Data[k]; ok {
				row = append(row, formatValue(v))
			} else {
				row = append(row, "")
			}
		}
		writeCSVRow(w, row)
	}
}

func (h *Handler) GetPublicForm(w http.ResponseWriter, r *http.Request) {
	formID, err := uuid.Parse(chi.URLParam(r, "formID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid form ID")
		return
	}

	version, err := h.forms.GetPublished(r.Context(), formID)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	resp := map[string]any{
		"form_id":        formID,
		"version_id":     version.ID,
		"version_number": version.VersionNumber,
		"definition":     domain.SanitizeDefinition(version.Definition),
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) SubmitPublicForm(w http.ResponseWriter, r *http.Request) {
	formID, err := uuid.Parse(chi.URLParam(r, "formID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid form ID")
		return
	}

	var data map[string]any
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	sub, err := h.submissions.Submit(r.Context(), formID, data, clientIP(r), r.UserAgent(), r.Header.Get("Idempotency-Key"))
	if err != nil {
		var valErrs domain.ValidationErrors
		if errors.As(err, &valErrs) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": valErrs})
			return
		}
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":              sub.ID,
		"form_version_id": sub.FormVersionID,
		"created_at":      sub.CreatedAt,
	})
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"uptime": time.Since(serverStartTime).String(),
	})
}

func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	if err := h.store.WaitForDB(r.Context(), 2*time.Second); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	stats := h.store.PoolStats()
	writeJSON(w, http.StatusOK, map[string]any{
		"requests_total":    requestCount.Load(),
		"uptime_seconds":    time.Since(serverStartTime).Seconds(),
		"db_total_conns":    stats.TotalConns,
		"db_idle_conns":     stats.IdleConns,
		"db_acquired_conns": stats.Acquired,
	})
}

type ctxKey string

const accountCtxKey ctxKey = "account"

func accountFromContext(ctx context.Context) *domain.Account {
	return ctx.Value(accountCtxKey).(*domain.Account)
}

func parsePagination(pageStr, sizeStr string) (int, int) {
	page, pageSize := 1, 20
	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}
	if s, err := strconv.Atoi(sizeStr); err == nil && s > 0 && s <= 100 {
		pageSize = s
	}
	return page, pageSize
}

func writeCSVRow(w http.ResponseWriter, fields []string) {
	for i, f := range fields {
		if i > 0 {
			_, _ = w.Write([]byte(","))
		}
		_, _ = w.Write([]byte(escapeCSV(f)))
	}
	_, _ = w.Write([]byte("\n"))
}

func escapeCSV(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func formatValue(v any) string {
	switch val := v.(type) {
	case string:
		return val
	default:
		b, _ := json.Marshal(val)
		return string(b)
	}
}
