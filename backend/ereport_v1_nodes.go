package main

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
)

const (
	ereportNodeStatusAprobado  = "aprobado"
	ereportNodeStatusReprobado = "reprobado"
	ereportNodeStatusNA        = "no_aplica"
)

// Per-report locks so concurrent node writes (section/group/item) cannot
// load-mutate-save and overwrite each other.
var ereportNodeLocks sync.Map // key owner/org/report → *sync.Mutex

func ereportReportNodeLock(ownerUserID, orgID, reportID string) *sync.Mutex {
	key := strings.TrimSpace(ownerUserID) + "/" + strings.TrimSpace(orgID) + "/" + strings.TrimSpace(reportID)
	v, _ := ereportNodeLocks.LoadOrStore(key, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// Additive granular mutations for API-key (v1) and session (web connector).
// Does not use or alter mergeAppend / replace semantics.

func mutateCreateSection() ereportNodeMutator {
	return func(payload map[string]any, body map[string]any) (any, error) {
		title := strings.TrimSpace(asString(body["title"]))
		if title == "" {
			return nil, apiWriteErr("invalid_request", "title required")
		}
		kind := strings.TrimSpace(asString(body["kind"]))
		if kind == "" {
			kind = "funcionalidades"
		}
		if kind != "funcionalidades" && kind != "subarticulos" {
			return nil, apiWriteErr("invalid_request", "kind must be funcionalidades or subarticulos")
		}
		id := strings.TrimSpace(asString(body["id"]))
		if id == "" {
			id = "section-" + randomID(10)
		}
		secs := asMapSlice(payload["sections"])
		for _, s := range secs {
			if strings.TrimSpace(asString(s["id"])) == id {
				return nil, apiWriteErr("conflict", "section id already exists")
			}
		}
		sec := map[string]any{
			"id":             id,
			"title":          title,
			"kind":           kind,
			"productHistory": asString(body["productHistory"]),
			"groups":         []any{},
			"items":          []any{},
		}
		secs = append(secs, sec)
		payload["sections"] = mapSliceToAny(secs)
		return sec, nil
	}
}

func mutatePatchSection(sectionID string) ereportNodeMutator {
	return func(payload map[string]any, body map[string]any) (any, error) {
		sec, idx, err := findSection(payload, sectionID)
		if err != nil {
			return nil, err
		}
		if v, ok := body["title"]; ok {
			title := strings.TrimSpace(asString(v))
			if title == "" {
				return nil, apiWriteErr("invalid_request", "title cannot be empty")
			}
			sec["title"] = title
		}
		if v, ok := body["productHistory"]; ok {
			sec["productHistory"] = asString(v)
		}
		if v, ok := body["kind"]; ok {
			kind := strings.TrimSpace(asString(v))
			if kind != "funcionalidades" && kind != "subarticulos" {
				return nil, apiWriteErr("invalid_request", "kind must be funcionalidades or subarticulos")
			}
			sec["kind"] = kind
		}
		secs := asMapSlice(payload["sections"])
		secs[idx] = sec
		payload["sections"] = mapSliceToAny(secs)
		return sec, nil
	}
}

func mutateCreateGroup(sectionID string) ereportNodeMutator {
	return func(payload map[string]any, body map[string]any) (any, error) {
		sec, secIdx, err := findSection(payload, sectionID)
		if err != nil {
			return nil, err
		}
		title := strings.TrimSpace(asString(body["title"]))
		if title == "" {
			return nil, apiWriteErr("invalid_request", "title required")
		}
		id := strings.TrimSpace(asString(body["id"]))
		if id == "" {
			id = "group-" + randomID(10)
		}
		groups := asMapSlice(sec["groups"])
		for _, g := range groups {
			if strings.TrimSpace(asString(g["id"])) == id {
				return nil, apiWriteErr("conflict", "group id already exists")
			}
		}
		grp := map[string]any{
			"id":             id,
			"title":          title,
			"productHistory": asString(body["productHistory"]),
			"items":          []any{},
		}
		groups = append(groups, grp)
		sec["groups"] = mapSliceToAny(groups)
		secs := asMapSlice(payload["sections"])
		secs[secIdx] = sec
		payload["sections"] = mapSliceToAny(secs)
		return grp, nil
	}
}

func mutatePatchGroup(sectionID, groupID string) ereportNodeMutator {
	return func(payload map[string]any, body map[string]any) (any, error) {
		sec, secIdx, err := findSection(payload, sectionID)
		if err != nil {
			return nil, err
		}
		grp, grpIdx, err := findGroup(sec, groupID)
		if err != nil {
			return nil, err
		}
		if v, ok := body["title"]; ok {
			title := strings.TrimSpace(asString(v))
			if title == "" {
				return nil, apiWriteErr("invalid_request", "title cannot be empty")
			}
			grp["title"] = title
		}
		if v, ok := body["productHistory"]; ok {
			grp["productHistory"] = asString(v)
		}
		groups := asMapSlice(sec["groups"])
		groups[grpIdx] = grp
		sec["groups"] = mapSliceToAny(groups)
		secs := asMapSlice(payload["sections"])
		secs[secIdx] = sec
		payload["sections"] = mapSliceToAny(secs)
		return grp, nil
	}
}

func mutateCreateItem(sectionID, groupID string) ereportNodeMutator {
	return func(payload map[string]any, body map[string]any) (any, error) {
		sec, secIdx, err := findSection(payload, sectionID)
		if err != nil {
			return nil, err
		}
		grp, grpIdx, err := findGroup(sec, groupID)
		if err != nil {
			return nil, err
		}
		id := strings.TrimSpace(asString(body["id"]))
		if id == "" {
			id = "item-" + randomID(10)
		}
		items := asMapSlice(grp["items"])
		for _, it := range items {
			if strings.TrimSpace(asString(it["id"])) == id {
				return nil, apiWriteErr("conflict", "item id already exists")
			}
		}
		item := emptyEreportItem(id)
		if v, ok := body["nombre"]; ok {
			item["nombre"] = asString(v)
		}
		if v, ok := body["incidencia"]; ok {
			item["incidencia"] = asString(v)
		}
		if v, ok := body["fechaIncidencia"]; ok {
			item["fechaIncidencia"] = asString(v)
		}
		if v, ok := body["solucion"]; ok {
			item["solucion"] = asString(v)
		}
		if v, ok := body["fechaSolucion"]; ok {
			item["fechaSolucion"] = asString(v)
		}
		if v, ok := body["imagesIncidencia"]; ok {
			item["imagesIncidencia"] = v
		}
		if err := applyEreportSeverityField(item, body, "severidadIncidencia"); err != nil {
			return nil, err
		}
		if err := applyEreportSeverityField(item, body, "severidadSolucion"); err != nil {
			return nil, err
		}
		item["status"] = ereportNodeStatusReprobado
		if v, ok := body["status"]; ok {
			st := asString(v)
			if st != "" && st != ereportNodeStatusReprobado {
				return nil, apiWriteErr("append_invalid_new_item_status", "new issues must have status reprobado")
			}
			item["status"] = ereportNodeStatusReprobado
		}
		if v, ok := body["checklist"]; ok {
			item["checklist"] = v
		}
		today := ereportTodayDate()
		if strings.TrimSpace(asString(item["fechaIncidencia"])) == "" {
			item["fechaIncidencia"] = today
		}
		// Express / connector creates bump the report date to the last-edit day.
		payload["reportDate"] = today
		// Web connector creates by title (nombre) first; incidencia content is filled later.
		if err := validateNewNodeItem(item); err != nil {
			return nil, err
		}
		items = append(items, item)
		grp["items"] = mapSliceToAny(items)
		groups := asMapSlice(sec["groups"])
		groups[grpIdx] = grp
		sec["groups"] = mapSliceToAny(groups)
		secs := asMapSlice(payload["sections"])
		secs[secIdx] = sec
		payload["sections"] = mapSliceToAny(secs)
		return item, nil
	}
}

func mutatePatchItem(sectionID, groupID, itemID string) ereportNodeMutator {
	return func(payload map[string]any, body map[string]any) (any, error) {
		sec, secIdx, err := findSection(payload, sectionID)
		if err != nil {
			return nil, err
		}
		grp, grpIdx, err := findGroup(sec, groupID)
		if err != nil {
			return nil, err
		}
		item, itemIdx, err := findItem(grp, itemID)
		if err != nil {
			return nil, err
		}
		if v, ok := body["nombre"]; ok {
			item["nombre"] = asString(v)
		}
		if v, ok := body["incidencia"]; ok {
			item["incidencia"] = asString(v)
		}
		if v, ok := body["fechaIncidencia"]; ok {
			item["fechaIncidencia"] = asString(v)
		}
		if v, ok := body["solucion"]; ok {
			item["solucion"] = asString(v)
		}
		if v, ok := body["fechaSolucion"]; ok {
			item["fechaSolucion"] = asString(v)
		}
		if err := applyEreportSeverityField(item, body, "severidadIncidencia"); err != nil {
			return nil, err
		}
		if err := applyEreportSeverityField(item, body, "severidadSolucion"); err != nil {
			return nil, err
		}
		if v, ok := body["status"]; ok {
			st := asString(v)
			if !validEreportItemStatus(st) {
				return nil, apiWriteErr("invalid_request", "status must be aprobado|reprobado|no_aplica|empty")
			}
			item["status"] = st
		}
		if v, ok := body["checklist"]; ok {
			item["checklist"] = v
		}
		if v, ok := body["imagesIncidencia"]; ok {
			item["imagesIncidencia"] = v
		}
		if v, ok := body["imagesSolucion"]; ok {
			item["imagesSolucion"] = v
		}
		items := asMapSlice(grp["items"])
		items[itemIdx] = item
		grp["items"] = mapSliceToAny(items)
		groups := asMapSlice(sec["groups"])
		groups[grpIdx] = grp
		sec["groups"] = mapSliceToAny(groups)
		secs := asMapSlice(payload["sections"])
		secs[secIdx] = sec
		payload["sections"] = mapSliceToAny(secs)
		return item, nil
	}
}

func mutateDeleteItem(sectionID, groupID, itemID string) ereportNodeMutator {
	return func(payload map[string]any, _ map[string]any) (any, error) {
		sec, secIdx, err := findSection(payload, sectionID)
		if err != nil {
			return nil, err
		}
		grp, grpIdx, err := findGroup(sec, groupID)
		if err != nil {
			return nil, err
		}
		if _, _, err := findItem(grp, itemID); err != nil {
			return nil, err
		}
		items := asMapSlice(grp["items"])
		kept := make([]map[string]any, 0, len(items))
		for _, it := range items {
			if asString(it["id"]) == itemID {
				continue
			}
			kept = append(kept, it)
		}
		grp["items"] = mapSliceToAny(kept)
		groups := asMapSlice(sec["groups"])
		groups[grpIdx] = grp
		sec["groups"] = mapSliceToAny(groups)
		secs := asMapSlice(payload["sections"])
		secs[secIdx] = sec
		payload["sections"] = mapSliceToAny(secs)
		return map[string]any{"id": itemID, "deleted": true}, nil
	}
}

func (a *App) ereportV1PostSectionHandler(w http.ResponseWriter, r *http.Request) {
	a.ereportV1MutateReport(w, r, mutateCreateSection())
}

func (a *App) ereportV1PatchSectionHandler(w http.ResponseWriter, r *http.Request) {
	a.ereportV1MutateReport(w, r, mutatePatchSection(r.PathValue("sectionId")))
}

func (a *App) ereportV1PostGroupHandler(w http.ResponseWriter, r *http.Request) {
	a.ereportV1MutateReport(w, r, mutateCreateGroup(r.PathValue("sectionId")))
}

func (a *App) ereportV1PatchGroupHandler(w http.ResponseWriter, r *http.Request) {
	a.ereportV1MutateReport(w, r, mutatePatchGroup(r.PathValue("sectionId"), r.PathValue("groupId")))
}

func (a *App) ereportV1PostItemHandler(w http.ResponseWriter, r *http.Request) {
	a.ereportV1MutateReport(w, r, mutateCreateItem(r.PathValue("sectionId"), r.PathValue("groupId")))
}

func (a *App) ereportV1PatchItemHandler(w http.ResponseWriter, r *http.Request) {
	a.ereportV1MutateReport(w, r, mutatePatchItem(r.PathValue("sectionId"), r.PathValue("groupId"), r.PathValue("itemId")))
}

func (a *App) ereportV1DeleteItemHandler(w http.ResponseWriter, r *http.Request) {
	// Mutate path always JSON-decodes the body; DELETE has none.
	r.Body = http.MaxBytesReader(w, io.NopCloser(strings.NewReader("{}")), 64)
	a.ereportV1MutateReport(w, r, mutateDeleteItem(r.PathValue("sectionId"), r.PathValue("groupId"), r.PathValue("itemId")))
}

type ereportNodeMutator func(payload map[string]any, body map[string]any) (node any, err error)

func (a *App) ereportV1MutateReport(w http.ResponseWriter, r *http.Request, mutate ereportNodeMutator) {
	user := apiUserFrom(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	a.ereportMutateReportNodes(w, r, user, "api-node", apiKeyPrefixFrom(r), mutate)
}

// Session-cookie path for hub + web connector (ereport and/or ereport-connector + ownership).
func (a *App) ereportSessionMutateReport(w http.ResponseWriter, r *http.Request, mutate ereportNodeMutator) {
	user := a.requireEreportOwnerWrite(w, r)
	if user == nil {
		return
	}
	if !a.requireEreportSessionNodeEntitlement(w, r, user) {
		return
	}
	a.ereportMutateReportNodes(w, r, user, "web-connector", "", mutate)
}

func (a *App) ereportMutateReportNodes(w http.ResponseWriter, r *http.Request, user *User, snapshotSource, keyPrefix string, mutate ereportNodeMutator) {
	orgID := r.PathValue("orgId")
	reportID := r.PathValue("reportId")
	lock := ereportReportNodeLock(user.ID, orgID, reportID)
	lock.Lock()
	defer lock.Unlock()

	meta, payload, err := a.ereport.loadReport(user.ID, orgID, reportID)
	if err != nil {
		a.writeEreportNotFound(w, r, orgID, reportID, ereportMissingReason(err))
		return
	}
	if a.rejectIfReportLocked(w, r, meta) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.EreportMaxPayloadBytes)
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if body == nil {
		body = map[string]any{}
	}
	working := deepCloneMap(payload)
	node, mutErr := mutate(working, body)
	if mutErr != nil {
		apiErr := asAPIWriteErr(mutErr)
		status := http.StatusBadRequest
		switch apiErr.Code {
		case "not_found":
			status = http.StatusNotFound
		case "conflict":
			status = http.StatusConflict
		}
		out := map[string]any{
			"error":      apiErr.Code,
			"message":    safeErrorMessage(apiErr.Code),
			"request_id": requestIDFrom(r, w),
		}
		if apiErr.Detail != "" {
			out["hint"] = apiErr.Detail
		}
		if apiErr.Code == "conflict" {
			out["message"] = "That resource already exists."
		}
		if apiErr.Code == "not_found" {
			out["message"] = safeErrorMessage("not_found")
		}
		writeJSON(w, status, out)
		return
	}
	var snapshotID string
	if payload != nil {
		sid, snapErr := a.ereport.saveSnapshot(user.ID, orgID, reportID, meta.Tema, snapshotSource, keyPrefix, payload)
		if snapErr != nil {
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
		snapshotID = sid
	}
	now := nowRFC3339()
	meta.UpdatedAt = now
	if d, ok := working["reportDate"].(string); ok {
		meta.ReportDate = strings.TrimSpace(d)
	}
	meta = displayMeta(user, meta)
	if a.wroteSaveReportError(w, r, a.ereport.saveReport(user.ID, meta, working)) {
		return
	}
	a.touchLibrary(user.ID, meta)
	ownerSafe := displayOwnerSafe(user.Email)
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = http.StatusCreated
	}
	out := map[string]any{
		"orgId":       orgID,
		"reportId":    reportID,
		"ownerUserId": user.ID,
		"ownerSafe":   ownerSafe,
		"viewUrl":     a.ereportViewURL(r, ownerSafe, orgID, reportID),
		"meta":        meta,
		"node":        node,
		"payload":     working,
	}
	if snapshotID != "" {
		out["snapshotId"] = snapshotID
	}
	writeJSON(w, status, out)
}

func (a *App) ereportPostSectionHandler(w http.ResponseWriter, r *http.Request) {
	a.ereportSessionMutateReport(w, r, mutateCreateSection())
}

func (a *App) ereportPatchSectionHandler(w http.ResponseWriter, r *http.Request) {
	sectionID := r.PathValue("sectionId")
	a.ereportSessionMutateReport(w, r, mutatePatchSection(sectionID))
}

func (a *App) ereportPostGroupHandler(w http.ResponseWriter, r *http.Request) {
	sectionID := r.PathValue("sectionId")
	a.ereportSessionMutateReport(w, r, mutateCreateGroup(sectionID))
}

func (a *App) ereportPatchGroupHandler(w http.ResponseWriter, r *http.Request) {
	sectionID := r.PathValue("sectionId")
	groupID := r.PathValue("groupId")
	a.ereportSessionMutateReport(w, r, mutatePatchGroup(sectionID, groupID))
}

func (a *App) ereportPostItemHandler(w http.ResponseWriter, r *http.Request) {
	sectionID := r.PathValue("sectionId")
	groupID := r.PathValue("groupId")
	a.ereportSessionMutateReport(w, r, mutateCreateItem(sectionID, groupID))
}

func (a *App) ereportPatchItemHandler(w http.ResponseWriter, r *http.Request) {
	sectionID := r.PathValue("sectionId")
	groupID := r.PathValue("groupId")
	itemID := r.PathValue("itemId")
	a.ereportSessionMutateReport(w, r, mutatePatchItem(sectionID, groupID, itemID))
}

func findSection(payload map[string]any, sectionID string) (map[string]any, int, error) {
	id := strings.TrimSpace(sectionID)
	if id == "" {
		return nil, -1, apiWriteErr("not_found", "section missing")
	}
	secs := asMapSlice(payload["sections"])
	for i, s := range secs {
		if strings.TrimSpace(asString(s["id"])) == id {
			return deepCloneMap(s), i, nil
		}
	}
	return nil, -1, apiWriteErr("not_found", "section not found")
}

func findGroup(sec map[string]any, groupID string) (map[string]any, int, error) {
	id := strings.TrimSpace(groupID)
	if id == "" {
		return nil, -1, apiWriteErr("not_found", "group missing")
	}
	groups := asMapSlice(sec["groups"])
	for i, g := range groups {
		if strings.TrimSpace(asString(g["id"])) == id {
			return deepCloneMap(g), i, nil
		}
	}
	return nil, -1, apiWriteErr("not_found", "group not found")
}

func findItem(grp map[string]any, itemID string) (map[string]any, int, error) {
	id := strings.TrimSpace(itemID)
	if id == "" {
		return nil, -1, apiWriteErr("not_found", "item missing")
	}
	items := asMapSlice(grp["items"])
	for i, it := range items {
		if strings.TrimSpace(asString(it["id"])) == id {
			return deepCloneMap(it), i, nil
		}
	}
	return nil, -1, apiWriteErr("not_found", "item not found")
}

func mapSliceToAny(in []map[string]any) []any {
	out := make([]any, 0, len(in))
	for _, m := range in {
		out = append(out, m)
	}
	return out
}

func validEreportItemStatus(st string) bool {
	switch st {
	case "", ereportNodeStatusAprobado, ereportNodeStatusReprobado, ereportNodeStatusNA:
		return true
	default:
		return false
	}
}

// applyEreportSeverityField sets optional item severity (1–5).
// Missing body key = no-op. null or 0 clears the field (omit from JSON).
// Other values → invalid_request. Never writes a default on legacy items.
func applyEreportSeverityField(item, body map[string]any, key string) error {
	v, ok := body[key]
	if !ok {
		return nil
	}
	if v == nil {
		delete(item, key)
		return nil
	}
	n, ok := coerceEreportSeverityInt(v)
	if !ok {
		return apiWriteErr("invalid_request", key+" must be 1–5, or null/0 to clear")
	}
	if n == 0 {
		delete(item, key)
		return nil
	}
	if n < 1 || n > 5 {
		return apiWriteErr("invalid_request", key+" must be 1–5, or null/0 to clear")
	}
	item[key] = n
	return nil
}

func coerceEreportSeverityInt(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case int32:
		return int(t), true
	case int64:
		return int(t), true
	case float64:
		if math.Trunc(t) != t {
			return 0, false
		}
		return int(t), true
	case float32:
		f := float64(t)
		if math.Trunc(f) != f {
			return 0, false
		}
		return int(t), true
	case json.Number:
		i, err := t.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	default:
		return 0, false
	}
}

// validateNewNodeItem allows creating an issue with only a title (nombre).
// Full report append mode still requires incidencia via validateNewAPIItem.
func validateNewNodeItem(it map[string]any) error {
	nombre := strings.TrimSpace(asString(it["nombre"]))
	text := strings.TrimSpace(asString(it["incidencia"]))
	if nombre == "" && text == "" {
		return apiWriteErr("append_invalid_new_item_status", "new issues require non-empty nombre or incidencia")
	}
	status := asString(it["status"])
	if status != ereportNodeStatusReprobado {
		return apiWriteErr("append_invalid_new_item_status", "new issues must have status reprobado")
	}
	if checklistLen(it["checklist"]) == 0 {
		it["checklist"] = []any{
			map[string]any{
				"id":      "ux-test",
				"label":   "UX Test",
				"checked": false,
			},
		}
	}
	return nil
}
