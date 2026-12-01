package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// branchMergeCounts is how many nodes the owner-branch merge kept, added, or replaced.
type branchMergeCounts struct {
	Kept     int `json:"kept"`
	Added    int `json:"added"`
	Replaced int `json:"replaced"`
}

type branchItemPlace struct {
	parent map[string]any
	item   map[string]any
}

// mergeOwnerBranchIntoMain unions main with the owner's branch.
// Main-only nodes stay in place. Branch-only nodes append to the branch parent.
// A shared id keeps main's parent and order; its fields come from the branch when they differ.
// Root keys absent from the branch stay. A root key the branch changes takes the branch value.
func mergeOwnerBranchIntoMain(mainPayload, branchPayload map[string]any) (map[string]any, branchMergeCounts) {
	out := deepCloneMap(mainPayload)
	branch := deepCloneMap(branchPayload)
	var counts branchMergeCounts
	mergeBranchRoot(out, branch, &counts)
	mergeBranchSections(out, asMapSlice(branch["sections"]), &counts)
	return out, counts
}

func mergeBranchRoot(out, branch map[string]any, counts *branchMergeCounts) {
	for k, bv := range branch {
		if k == "sections" {
			continue
		}
		mv, exists := out[k]
		if !exists {
			out[k] = deepCloneAny(bv)
			counts.Added++
			continue
		}
		if jsonValuesEqual(mv, bv) {
			counts.Kept++
			continue
		}
		out[k] = deepCloneAny(bv)
		counts.Replaced++
	}
}

func mergeBranchSections(out map[string]any, branchSections []map[string]any, counts *branchMergeCounts) {
	secByID := indexByID(asMapSlice(out["sections"]))
	groupByID := map[string]map[string]any{}
	itemByID := map[string]*branchItemPlace{}
	for _, sec := range asMapSlice(out["sections"]) {
		indexBranchGroups(sec, groupByID)
		indexBranchItems(sec, itemByID)
	}
	seenSections := map[string]bool{}
	seenGroups := map[string]bool{}
	seenItems := map[string]bool{}
	for _, brSec := range branchSections {
		sid := strings.TrimSpace(asString(brSec["id"]))
		if sid == "" || seenSections[sid] {
			continue
		}
		seenSections[sid] = true
		dest := secByID[sid]
		if dest == nil {
			dest = cloneNodeMeta(brSec, "groups", "items")
			dest["groups"] = []any{}
			if _, hasItems := brSec["items"]; hasItems {
				dest["items"] = []any{}
			}
			appendBranchChild(out, "sections", dest)
			secByID[sid] = dest
			counts.Added++
		} else {
			mergeBranchNodeMeta(dest, brSec, counts, "groups", "items")
		}
		for _, brGrp := range asMapSlice(brSec["groups"]) {
			absorbBranchGroup(brGrp, dest, groupByID, itemByID, seenGroups, seenItems, counts)
		}
		takeBranchItems(brSec, dest, itemByID, seenItems, counts)
	}
}

func absorbBranchGroup(brGrp, destSection map[string]any, groupByID map[string]map[string]any, itemByID map[string]*branchItemPlace, seenGroups, seenItems map[string]bool, counts *branchMergeCounts) {
	gid := strings.TrimSpace(asString(brGrp["id"]))
	if gid == "" || seenGroups[gid] {
		return
	}
	seenGroups[gid] = true
	dest := groupByID[gid]
	if dest == nil {
		dest = cloneNodeMeta(brGrp, "items")
		dest["items"] = []any{}
		appendBranchChild(destSection, "groups", dest)
		groupByID[gid] = dest
		counts.Added++
	} else {
		mergeBranchNodeMeta(dest, brGrp, counts, "items")
	}
	takeBranchItems(brGrp, dest, itemByID, seenItems, counts)
}

func takeBranchItems(brParent, destParent map[string]any, itemByID map[string]*branchItemPlace, seen map[string]bool, counts *branchMergeCounts) {
	for _, brItem := range asMapSlice(brParent["items"]) {
		iid := strings.TrimSpace(asString(brItem["id"]))
		if iid == "" || seen[iid] {
			continue
		}
		seen[iid] = true
		if place, ok := itemByID[iid]; ok && place != nil {
			if ereportItemLocked(place.item) || jsonEqual(place.item, brItem) {
				counts.Kept++
				continue
			}
			next := deepCloneMap(brItem)
			if !replaceBranchChild(place.parent, "items", iid, next) {
				continue
			}
			place.item = next
			counts.Replaced++
			continue
		}
		next := deepCloneMap(brItem)
		appendBranchChild(destParent, "items", next)
		itemByID[iid] = &branchItemPlace{parent: destParent, item: next}
		counts.Added++
	}
}

func mergeBranchNodeMeta(dst, src map[string]any, counts *branchMergeCounts, childKeys ...string) {
	if jsonEqual(nodeMeta(dst, childKeys...), nodeMeta(src, childKeys...)) {
		counts.Kept++
		return
	}
	skip := map[string]bool{}
	for _, k := range childKeys {
		skip[k] = true
	}
	for k := range dst {
		if skip[k] {
			continue
		}
		if _, ok := src[k]; !ok {
			delete(dst, k)
		}
	}
	for k, v := range src {
		if skip[k] {
			continue
		}
		dst[k] = deepCloneAny(v)
	}
	counts.Replaced++
}

func nodeMeta(src map[string]any, childKeys ...string) map[string]any {
	return cloneNodeMeta(src, childKeys...)
}

func cloneNodeMeta(src map[string]any, childKeys ...string) map[string]any {
	skip := map[string]bool{}
	for _, k := range childKeys {
		skip[k] = true
	}
	out := map[string]any{}
	for k, v := range src {
		if skip[k] {
			continue
		}
		out[k] = deepCloneAny(v)
	}
	return out
}

func indexBranchGroups(sec map[string]any, groupByID map[string]map[string]any) {
	for _, grp := range asMapSlice(sec["groups"]) {
		gid := strings.TrimSpace(asString(grp["id"]))
		if gid == "" {
			continue
		}
		if _, ok := groupByID[gid]; ok {
			continue
		}
		groupByID[gid] = grp
	}
}

func indexBranchItems(parent map[string]any, itemByID map[string]*branchItemPlace) {
	for _, it := range asMapSlice(parent["items"]) {
		iid := strings.TrimSpace(asString(it["id"]))
		if iid == "" {
			continue
		}
		if _, ok := itemByID[iid]; ok {
			continue
		}
		itemByID[iid] = &branchItemPlace{parent: parent, item: it}
	}
	for _, grp := range asMapSlice(parent["groups"]) {
		indexBranchItems(grp, itemByID)
	}
}

func appendBranchChild(parent map[string]any, key string, child map[string]any) {
	arr, _ := parent[key].([]any)
	parent[key] = append(arr, child)
}

func replaceBranchChild(parent map[string]any, key, id string, next map[string]any) bool {
	arr, ok := parent[key].([]any)
	if !ok {
		return false
	}
	for i, el := range arr {
		m, ok := el.(map[string]any)
		if !ok || strings.TrimSpace(asString(m["id"])) != id {
			continue
		}
		arr[i] = next
		parent[key] = arr
		return true
	}
	return false
}

func jsonValuesEqual(a, b any) bool {
	ab, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	return string(ab) == string(bb)
}

func (a *App) ereportMergeOwnerBranchHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireEreportOwnerWrite(w, r)
	if user == nil {
		return
	}
	meta, mainPayload, ok := a.ownerLoadReport(w, r, user)
	if !ok {
		return
	}
	if a.rejectIfReportLocked(w, r, meta) {
		return
	}
	if _, err := a.ereport.loadBranchMeta(user.ID, meta.OrgID, meta.ID, user.ID); err != nil {
		if errors.Is(err, errEreportNotFound) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	branchPayload, err := a.ereport.loadBranchPayload(user.ID, meta.OrgID, meta.ID, user.ID)
	if err != nil {
		if errors.Is(err, errEreportNotFound) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	tema := meta.Tema
	if n, ok := mainPayload["reportName"].(string); ok && strings.TrimSpace(n) != "" {
		tema = strings.TrimSpace(n)
	}
	if _, err := a.ereport.saveSnapshot(user.ID, meta.OrgID, meta.ID, tema, "antes de fusionar rama", "", deepCloneMap(mainPayload)); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	merged, counts := mergeOwnerBranchIntoMain(mainPayload, branchPayload)
	merged = canonicalizeEreportPayload(merged, meta.OrgID, meta.ID)
	if n, ok := merged["reportNumber"].(string); ok {
		meta.ReportNumber = n
	}
	if d, ok := merged["reportDate"].(string); ok {
		meta.ReportDate = d
	}
	meta.UpdatedAt = nowRFC3339()
	meta = displayMeta(user, meta)
	if err := a.ereport.saveReport(user.ID, meta, merged); err != nil {
		if a.wroteSaveReportError(w, r, err) {
			return
		}
	}
	a.touchLibrary(user.ID, meta)
	a.auditEvent(r, "ereport_branch_merge", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"meta":    meta,
		"payload": merged,
		"counts":  counts,
	})
}

func (a *App) ereportMergeOwnerBranchDenied(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	if a.requireEreportUser(w, r) == nil {
		return
	}
	a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
}
