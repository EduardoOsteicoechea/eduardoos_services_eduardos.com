package main

import (
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// A branch is a frozen snapshot of the main report. Creating one copies the
// main payload once. Later edits on main do not change the snapshot, and this
// API does not write the snapshot back.

func (a *App) ereportV1OwnedReport(w http.ResponseWriter, r *http.Request) (*User, ereportMeta, map[string]any, bool) {
	user := apiUserFrom(r)
	orgID := r.PathValue("orgId")
	reportID := r.PathValue("reportId")
	meta, payload, err := a.ereport.loadReport(user.ID, orgID, reportID)
	if err != nil {
		a.writeEreportNotFound(w, r, orgID, reportID, ereportMissingReason(err))
		return nil, ereportMeta{}, nil, false
	}
	return user, meta, payload, true
}

func v1BranchCard(meta ereportBranchMeta) map[string]any {
	label := strings.TrimSpace(meta.CreatorLabel)
	if strings.Contains(label, "@") {
		label = displayOwnerSafe(label)
	}
	return map[string]any{
		"branchId":            meta.CreatorUserID,
		"creatorUserId":       meta.CreatorUserID,
		"creatorLabel":        label,
		"createdAt":           meta.CreatedAt,
		"updatedAt":           meta.UpdatedAt,
		"forkedFromUpdatedAt": meta.ForkedFromUpdatedAt,
		"snapshot":            true,
	}
}

func (a *App) ereportBranchViewURL(r *http.Request, ownerSafe, orgID, reportID, creatorUserID string) string {
	raw := a.ereportViewURL(r, ownerSafe, orgID, reportID)
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	q.Set("branchUser", creatorUserID)
	u.RawQuery = q.Encode()
	return u.String()
}

func (a *App) ensureOwnerBranchSnapshot(user *User, meta ereportMeta, main map[string]any) (ereportBranchMeta, bool, error) {
	existing, err := a.ereport.loadBranchMeta(user.ID, meta.OrgID, meta.ID, user.ID)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, errEreportNotFound) {
		return ereportBranchMeta{}, false, err
	}
	now := nowRFC3339()
	branch := ereportBranchMeta{
		CreatorUserID:       user.ID,
		CreatorLabel:        user.Email,
		CreatedAt:           now,
		UpdatedAt:           now,
		ForkedFromUpdatedAt: meta.UpdatedAt,
	}
	if err := a.ereport.saveBranchPayload(user.ID, meta.OrgID, meta.ID, user.ID, deepCloneMap(main)); err != nil {
		return ereportBranchMeta{}, false, err
	}
	if err := a.ereport.saveBranchSessions(user.ID, meta.OrgID, meta.ID, user.ID, ereportBranchSessionFile{}); err != nil {
		return ereportBranchMeta{}, false, err
	}
	if err := a.ereport.saveBranchMeta(user.ID, meta.OrgID, meta.ID, branch); err != nil {
		return ereportBranchMeta{}, false, err
	}
	return branch, true, nil
}

func (a *App) writeV1BranchSnapshot(w http.ResponseWriter, r *http.Request, user *User, meta ereportMeta, branch ereportBranchMeta, created bool) {
	payload, err := a.ereport.loadBranchPayload(user.ID, meta.OrgID, meta.ID, branch.CreatorUserID)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	payload = rewriteEreportImageURLsForV1(deepCloneMap(payload), meta.OrgID, meta.ID)
	ownerSafe := displayOwnerSafe(user.Email)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{
		"orgId":       meta.OrgID,
		"reportId":    meta.ID,
		"ownerUserId": user.ID,
		"ownerSafe":   ownerSafe,
		"source":      "branch",
		"snapshot":    true,
		"created":     created,
		"viewUrl":     a.ereportBranchViewURL(r, ownerSafe, meta.OrgID, meta.ID, branch.CreatorUserID),
		"branch":      v1BranchCard(branch),
		"payload":     payload,
	})
}

func (a *App) ereportV1ListBranchesHandler(w http.ResponseWriter, r *http.Request) {
	user, meta, _, ok := a.ereportV1OwnedReport(w, r)
	if !ok {
		return
	}
	metas, err := a.ereport.listBranchMetas(user.ID, meta.OrgID, meta.ID)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	sort.Slice(metas, func(i, j int) bool {
		if metas[i].CreatedAt == metas[j].CreatedAt {
			return metas[i].CreatorUserID < metas[j].CreatorUserID
		}
		return metas[i].CreatedAt < metas[j].CreatedAt
	})
	items := make([]map[string]any, 0, len(metas))
	for _, branch := range metas {
		items = append(items, v1BranchCard(branch))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"orgId":    meta.OrgID,
		"reportId": meta.ID,
		"count":    len(items),
		"items":    items,
	})
}

func (a *App) ereportV1CreateBranchHandler(w http.ResponseWriter, r *http.Request) {
	user, meta, payload, ok := a.ereportV1OwnedReport(w, r)
	if !ok {
		return
	}
	if !validEreportID(user.ID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	branch, created, err := a.ensureOwnerBranchSnapshot(user, meta, payload)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if created {
		a.auditEvent(r, "ereport_branch_create", "ok", user.ID)
	}
	a.writeV1BranchSnapshot(w, r, user, meta, branch, created)
}

func (a *App) writeV1MainReport(w http.ResponseWriter, r *http.Request, user *User, meta ereportMeta, payload map[string]any) {
	payload = rewriteEreportImageURLsForV1(deepCloneMap(payload), meta.OrgID, meta.ID)
	ownerSafe := displayOwnerSafe(user.Email)
	writeJSON(w, http.StatusOK, map[string]any{
		"orgId":       meta.OrgID,
		"reportId":    meta.ID,
		"ownerUserId": user.ID,
		"ownerSafe":   ownerSafe,
		"source":      "main",
		"snapshot":    false,
		"viewUrl":     a.ereportViewURL(r, ownerSafe, meta.OrgID, meta.ID),
		"branch": map[string]any{
			"branchId": "main",
			"kind":     "main",
		},
		"payload": payload,
	})
}

func (a *App) ereportV1GetBranchHandler(w http.ResponseWriter, r *http.Request) {
	user, meta, payload, ok := a.ereportV1OwnedReport(w, r)
	if !ok {
		return
	}
	creatorID := strings.TrimSpace(r.PathValue("userId"))
	if strings.EqualFold(creatorID, "main") {
		a.writeV1MainReport(w, r, user, meta, payload)
		return
	}
	if !validEreportID(creatorID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	branch, err := a.ereport.loadBranchMeta(user.ID, meta.OrgID, meta.ID, creatorID)
	if errors.Is(err, errEreportNotFound) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.writeV1BranchSnapshot(w, r, user, meta, branch, false)
}
