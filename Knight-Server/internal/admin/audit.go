package admin

import (
	"log/slog"
	"net/http"
	"strings"
)

type paginatedAuditLogsResponse struct {
	Items    []AuditLogItem `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	page, pageSize, ok := parsePagination(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid page or page_size")
		return
	}

	q := r.URL.Query()
	filter := AuditLogFilter{
		Operator:   strings.TrimSpace(q.Get("operator")),
		Action:     strings.TrimSpace(q.Get("action")),
		TargetType: strings.TrimSpace(q.Get("target_type")),
		TargetID:   strings.TrimSpace(q.Get("target_id")),
		Page:       page,
		PageSize:   pageSize,
	}

	items, total, err := s.deps.Store.ListAuditLogs(r.Context(), filter)
	if err != nil {
		slog.Error("admin list audit logs failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if items == nil {
		items = []AuditLogItem{}
	}
	for i := range items {
		items[i].BeforeJSON = normalizeJSONRaw(items[i].BeforeJSON)
		items[i].AfterJSON = normalizeJSONRaw(items[i].AfterJSON)
	}

	writeJSON(w, http.StatusOK, paginatedAuditLogsResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}
