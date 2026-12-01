package main

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
)

const maxRequestIDLen = 64

var requestIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

var safeMessages = map[string]string{
	"invalid_request":                "Check the form and try again.",
	"unauthorized":                   "Sign in to continue.",
	"invite_session_expired":         "This invite session expired. Reload the invite link to continue.",
	"invalid_credentials":            "Sign-in failed.",
	"forbidden":                      "The request was rejected.",
	"csrf_invalid":                   "Security check failed. Try again.",
	"rate_limited":                   "Too many attempts. Try later.",
	"conflict":                       "That username is already taken.",
	"report_locked":                  "This report is locked.",
	"branch_session_active":          "An editing session is already running on this branch.",
	"material_limit_reached":         "Máximo 4 materiales por actividad.",
	"payload_too_large":              "That file is too large.",
	"image_too_large":                "That image is too large. Use a JPG, PNG, or WebP under 10 MB (max 8192 px).",
	"invalid_image":                  "Unsupported image. Use a JPG, PNG, or WebP file.",
	"unsupported_media":              "Use a JPEG, PNG, or WebP image.",
	"not_found":                      "Not found.",
	"report_storage_missing":         "Report storage is missing or unreadable for this org/report id.",
	"append_existing_item_modified":  "API append cannot modify or remove existing issues.",
	"append_invalid_new_item_status": "New append items need incidencia text and status reprobado.",
	"replace_confirm_required":       "mode replace requires confirmOverwrite:true.",
	"pairing_invalid":                "Those pairing codes are invalid or expired.",
	"device_revoked":                 "This device was revoked. Pair again from eEyes.",
	"device_expired":                 "This device session expired. Pair again from eEyes.",
	"internal_error":                 "Something went wrong.",
}

func normalizeErrorCode(code string) string {
	switch strings.TrimSpace(code) {
	case "not found":
		return "not_found"
	case "":
		return "internal_error"
	default:
		return code
	}
}

func safeErrorMessage(code string) string {
	code = normalizeErrorCode(code)
	if msg, ok := safeMessages[code]; ok {
		return msg
	}
	return safeMessages["internal_error"]
}

func sanitizeRequestID(raw string) string {
	id := strings.TrimSpace(raw)
	if len(id) > maxRequestIDLen {
		id = id[:maxRequestIDLen]
	}
	if requestIDRe.MatchString(id) {
		return id
	}
	return randomID(16)
}

func requestIDFrom(r *http.Request, w http.ResponseWriter) string {
	if r != nil {
		if id, ok := r.Context().Value(requestIDContextKey).(string); ok && id != "" {
			return id
		}
	}
	if w != nil {
		if id := strings.TrimSpace(w.Header().Get("X-Request-ID")); id != "" {
			return id
		}
	}
	id := randomID(16)
	if w != nil {
		w.Header().Set("X-Request-ID", id)
	}
	return id
}

func (a *App) writeSafeError(w http.ResponseWriter, r *http.Request, status int, code string) {
	a.writeAPIError(w, r, status, code, "")
}

func (a *App) writeEreportNotFound(w http.ResponseWriter, r *http.Request, orgID, reportID, reason string) {
	code := "report_storage_missing"
	if reason == "org_missing" {
		code = "not_found"
	}
	id := requestIDFrom(r, w)
	payload := map[string]any{
		"error":      code,
		"message":    safeErrorMessage(code),
		"request_id": id,
	}
	if orgID != "" {
		payload["orgId"] = orgID
	}
	if reportID != "" {
		payload["reportId"] = reportID
	}
	if reason != "" {
		payload["reason"] = reason
	}
	writeJSON(w, http.StatusNotFound, payload)
}

func ereportMissingReason(err error) string {
	switch {
	case errors.Is(err, errEreportTraversal), errors.Is(err, errEreportPath):
		return "invalid_id"
	case errors.Is(err, errEreportNotFound):
		return "meta_or_payload_missing"
	default:
		return "unreadable"
	}
}

func (a *App) writeAPIError(w http.ResponseWriter, r *http.Request, status int, code, debug string) {
	code = normalizeErrorCode(code)
	id := requestIDFrom(r, w)
	payload := map[string]any{
		"error":      code,
		"message":    safeErrorMessage(code),
		"request_id": id,
	}
	if debug != "" && a.allowClientDebug(r) {
		payload["debug"] = redactLogValue(debug)
	}
	writeJSON(w, status, payload)
}

func (a *App) allowClientDebug(r *http.Request) bool {
	if a.cfg.AppEnv == "development" {
		return true
	}
	if !a.cfg.EnableDiagnostics || r == nil {
		return false
	}
	user := a.currentUser(r)
	return user != nil && user.Role == roleAdmin
}
