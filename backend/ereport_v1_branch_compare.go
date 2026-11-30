package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
)

var errCompareRef = errors.New("compare ref")

// ereportV1CompareBranchesHandler diffs two snapshots, or a snapshot and the
// live main report. It does not write either side.
func (a *App) ereportV1CompareBranchesHandler(w http.ResponseWriter, r *http.Request) {
	user, meta, main, ok := a.ereportV1OwnedReport(w, r)
	if !ok {
		return
	}
	leftRef := strings.TrimSpace(r.URL.Query().Get("left"))
	rightRef := strings.TrimSpace(r.URL.Query().Get("right"))
	if leftRef == "" || rightRef == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	leftSide, leftPayload, err := a.loadCompareSide(user, meta, main, leftRef)
	if errors.Is(err, errCompareRef) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if errors.Is(err, errEreportNotFound) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	rightSide, rightPayload, err := a.loadCompareSide(user, meta, main, rightRef)
	if errors.Is(err, errCompareRef) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if errors.Is(err, errEreportNotFound) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	diff := compareBranchPayloads(leftPayload, rightPayload)
	writeJSON(w, http.StatusOK, map[string]any{
		"orgId":         meta.OrgID,
		"reportId":      meta.ID,
		"merge":         false,
		"left":          leftSide,
		"right":         rightSide,
		"counts":        diff["counts"],
		"reportChanges": diff["reportChanges"],
		"onlyLeft":      diff["onlyLeft"],
		"onlyRight":     diff["onlyRight"],
		"changed":       diff["changed"],
	})
}

func (a *App) loadCompareSide(user *User, meta ereportMeta, main map[string]any, ref string) (map[string]any, map[string]any, error) {
	if strings.EqualFold(ref, "main") {
		return map[string]any{"kind": "main"}, main, nil
	}
	if !validEreportID(ref) {
		return nil, nil, errCompareRef
	}
	branch, err := a.ereport.loadBranchMeta(user.ID, meta.OrgID, meta.ID, ref)
	if err != nil {
		return nil, nil, err
	}
	payload, err := a.ereport.loadBranchPayload(user.ID, meta.OrgID, meta.ID, ref)
	if err != nil {
		return nil, nil, err
	}
	side := v1BranchCard(branch)
	side["kind"] = "branch"
	return side, payload, nil
}

type branchCompareItem struct {
	id           string
	nombre       string
	status       string
	incidencia   string
	solucion     string
	checklist    string
	sectionTitle string
	groupTitle   string
}

func compareBranchPayloads(left, right map[string]any) map[string]any {
	leftItems := indexBranchCompareItems(left)
	rightItems := indexBranchCompareItems(right)
	ids := map[string]bool{}
	for id := range leftItems {
		ids[id] = true
	}
	for id := range rightItems {
		ids[id] = true
	}
	ordered := make([]string, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)

	onlyLeft := []map[string]any{}
	onlyRight := []map[string]any{}
	changed := []map[string]any{}
	same := 0
	for _, id := range ordered {
		l, lok := leftItems[id]
		r, rok := rightItems[id]
		switch {
		case lok && !rok:
			onlyLeft = append(onlyLeft, l.summary())
		case rok && !lok:
			onlyRight = append(onlyRight, r.summary())
		default:
			fields, leftVals, rightVals := l.diff(r)
			if len(fields) == 0 {
				same++
				continue
			}
			changed = append(changed, map[string]any{
				"id":           id,
				"nombre":       l.nombre,
				"sectionTitle": l.sectionTitle,
				"groupTitle":   l.groupTitle,
				"fields":       fields,
				"left":         leftVals,
				"right":        rightVals,
			})
		}
	}
	return map[string]any{
		"counts": map[string]int{
			"onlyLeft":  len(onlyLeft),
			"onlyRight": len(onlyRight),
			"changed":   len(changed),
			"same":      same,
		},
		"reportChanges": compareReportFields(left, right),
		"onlyLeft":      onlyLeft,
		"onlyRight":     onlyRight,
		"changed":       changed,
	}
}

func (it branchCompareItem) summary() map[string]any {
	return map[string]any{
		"id":           it.id,
		"nombre":       it.nombre,
		"status":       it.status,
		"incidencia":   it.incidencia,
		"sectionTitle": it.sectionTitle,
		"groupTitle":   it.groupTitle,
	}
}

func (it branchCompareItem) diff(other branchCompareItem) (fields []string, leftVals, rightVals map[string]string) {
	pairs := []struct {
		name  string
		left  string
		right string
	}{
		{"nombre", it.nombre, other.nombre},
		{"status", it.status, other.status},
		{"incidencia", it.incidencia, other.incidencia},
		{"solucion", it.solucion, other.solucion},
		{"checklist", it.checklist, other.checklist},
	}
	leftVals = map[string]string{}
	rightVals = map[string]string{}
	for _, pair := range pairs {
		if pair.left == pair.right {
			continue
		}
		fields = append(fields, pair.name)
		leftVals[pair.name] = pair.left
		rightVals[pair.name] = pair.right
	}
	return fields, leftVals, rightVals
}

func compareReportFields(left, right map[string]any) []map[string]any {
	out := []map[string]any{}
	for _, field := range []string{"reportName", "reportDate", "reportNumber"} {
		lv := asString(left[field])
		rv := asString(right[field])
		if lv == rv {
			continue
		}
		out = append(out, map[string]any{"field": field, "left": lv, "right": rv})
	}
	return out
}

func indexBranchCompareItems(payload map[string]any) map[string]branchCompareItem {
	out := map[string]branchCompareItem{}
	if payload == nil {
		return out
	}
	for _, sec := range asMapSlice(payload["sections"]) {
		sectionTitle := asString(sec["title"])
		add := func(it map[string]any, groupTitle string) {
			id := strings.TrimSpace(asString(it["id"]))
			if id == "" {
				return
			}
			raw, _ := json.Marshal(it["checklist"])
			out[id] = branchCompareItem{
				id:           id,
				nombre:       asString(it["nombre"]),
				status:       asString(it["status"]),
				incidencia:   asString(it["incidencia"]),
				solucion:     asString(it["solucion"]),
				checklist:    string(raw),
				sectionTitle: sectionTitle,
				groupTitle:   groupTitle,
			}
		}
		for _, it := range asMapSlice(sec["items"]) {
			add(it, "")
		}
		for _, grp := range asMapSlice(sec["groups"]) {
			groupTitle := asString(grp["title"])
			for _, it := range asMapSlice(grp["items"]) {
				add(it, groupTitle)
			}
		}
	}
	return out
}
