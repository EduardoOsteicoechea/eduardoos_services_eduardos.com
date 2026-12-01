package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestMergeOwnerBranchIntoMainPrefersBranchEdits(t *testing.T) {
	mainPayload := map[string]any{
		"reportName": "desde-main",
		"onlyMain":   "se-queda",
		"sections": []any{
			map[string]any{
				"id": "section-a", "title": "A",
				"groups": []any{
					map[string]any{
						"id": "group-1", "title": "General",
						"items": []any{
							map[string]any{"id": "same", "incidencia": "igual", "solucion": ""},
							map[string]any{"id": "edited", "incidencia": "vieja", "solucion": "main", "imagesIncidencia": []any{}},
							map[string]any{"id": "only-main", "incidencia": "solo-main"},
						},
					},
				},
			},
			map[string]any{
				"id": "section-main", "title": "Solo main",
				"groups": []any{
					map[string]any{
						"id": "group-main", "title": "Main",
						"items": []any{map[string]any{"id": "item-main", "incidencia": "en-main"}},
					},
				},
			},
		},
	}
	branchPayload := map[string]any{
		"reportName": "desde-rama",
		"onlyBranch": "nueva",
		"sections": []any{
			map[string]any{
				"id": "section-a", "title": "A desde rama",
				"groups": []any{
					map[string]any{
						"id": "group-1", "title": "General",
						"items": []any{
							map[string]any{"id": "same", "incidencia": "igual", "solucion": ""},
						},
					},
					map[string]any{
						"id": "group-moved", "title": "Movido",
						"items": []any{
							map[string]any{
								"id": "edited", "incidencia": "nueva", "solucion": "rama",
								"imagesIncidencia": []any{map[string]any{"id": "img1", "url": "/img1"}},
							},
							map[string]any{"id": "only-branch", "incidencia": "solo-rama"},
						},
					},
				},
			},
			map[string]any{
				"id": "section-b", "title": "Nueva",
				"groups": []any{
					map[string]any{
						"id": "group-b", "title": "B",
						"items": []any{map[string]any{"id": "item-b", "incidencia": "en-rama"}},
					},
				},
			},
		},
	}

	merged, counts := mergeOwnerBranchIntoMain(mainPayload, branchPayload)
	if merged["reportName"] != "desde-rama" {
		t.Fatalf("reportName: %#v", merged["reportName"])
	}
	if merged["onlyMain"] != "se-queda" || merged["onlyBranch"] != "nueva" {
		t.Fatalf("root keys: %#v", merged)
	}
	if counts.Added < 4 || counts.Replaced < 2 {
		t.Fatalf("counts: %+v", counts)
	}

	sections := asMapSlice(merged["sections"])
	if len(sections) != 3 || asString(sections[0]["id"]) != "section-a" || asString(sections[1]["id"]) != "section-main" || asString(sections[2]["id"]) != "section-b" {
		t.Fatalf("section order: %#v", sectionIDs(sections))
	}
	if asString(sections[0]["title"]) != "A desde rama" {
		t.Fatalf("section title: %#v", sections[0]["title"])
	}
	groups := asMapSlice(sections[0]["groups"])
	if len(groups) != 2 || asString(groups[0]["id"]) != "group-1" || asString(groups[1]["id"]) != "group-moved" {
		t.Fatalf("groups: %#v", sectionIDs(groups))
	}
	items := asMapSlice(groups[0]["items"])
	if len(items) != 3 {
		t.Fatalf("group-1 items: %d", len(items))
	}
	if asString(items[0]["id"]) != "same" || asString(items[0]["incidencia"]) != "igual" {
		t.Fatalf("unchanged item: %#v", items[0])
	}
	if asString(items[1]["id"]) != "edited" || asString(items[1]["incidencia"]) != "nueva" || asString(items[1]["solucion"]) != "rama" {
		t.Fatalf("edited item left its main group: %#v", items[1])
	}
	imgs := asMapSlice(items[1]["imagesIncidencia"])
	if len(imgs) != 1 || asString(imgs[0]["id"]) != "img1" {
		t.Fatalf("images: %#v", items[1]["imagesIncidencia"])
	}
	if asString(items[2]["id"]) != "only-main" {
		t.Fatalf("main-only item dropped: %#v", items[2])
	}
	moved := asMapSlice(groups[1]["items"])
	if len(moved) != 1 || asString(moved[0]["id"]) != "only-branch" {
		t.Fatalf("new group should only gain the new item: %#v", moved)
	}
	if asString(asMapSlice(asMapSlice(sections[2]["groups"])[0]["items"])[0]["incidencia"]) != "en-rama" {
		t.Fatal("new section item missing")
	}
	if asString(asMapSlice(asMapSlice(sections[1]["groups"])[0]["items"])[0]["id"]) != "item-main" {
		t.Fatal("main-only section dropped")
	}
}

func TestEreportMergeOwnerBranchWritesMainOnly(t *testing.T) {
	app := newTestApp(false)
	if err := app.grantEntitlement("member-1", productEreport); err != nil {
		t.Fatal(err)
	}
	created := app.doJSON(t, "member@eduardoos.com", http.MethodPost, "/api/ereport/orgs", `{"name":"MergeOrg","firstReportName":"Main"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	body := decodeMap(t, created)
	orgID := body["org"].(map[string]any)["id"].(string)
	reportID := body["report"].(map[string]any)["id"].(string)
	base := "/api/ereport/orgs/" + orgID + "/reports/" + reportID

	missing := app.doJSON(t, "member@eduardoos.com", http.MethodPost, base+"/branches/merge", `{}`)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("merge without branch: %d %s", missing.Code, missing.Body.String())
	}

	first := app.doJSON(t, "member@eduardoos.com", http.MethodPost, base+"/branches", `{}`)
	if first.Code != http.StatusCreated {
		t.Fatalf("create branch: %d %s", first.Code, first.Body.String())
	}

	mainPayload := deepCloneMap(decodeMap(t, app.doJSON(t, "member@eduardoos.com", http.MethodGet, base, ""))["payload"].(map[string]any))
	mainPayload["reportName"] = "desde-main"
	mainItems := firstItemParent(t, mainPayload)
	mainItems["items"] = append(mainItems["items"].([]any), map[string]any{"id": "only-main", "incidencia": "solo-main", "solucion": ""})
	sections := mainPayload["sections"].([]any)
	sections = append(sections, map[string]any{
		"id": "section-main", "title": "Solo main",
		"groups": []any{map[string]any{
			"id": "group-main", "title": "Main",
			"items": []any{map[string]any{"id": "item-main", "incidencia": "en-main"}},
		}},
	})
	mainPayload["sections"] = sections
	raw, _ := json.Marshal(map[string]any{"payload": mainPayload, "tema": "desde-main"})
	if rec := app.doJSON(t, "member@eduardoos.com", http.MethodPut, base, string(raw)); rec.Code != http.StatusOK {
		t.Fatalf("main put: %d %s", rec.Code, rec.Body.String())
	}

	branchPayload := deepCloneMap(decodeMap(t, app.doJSON(t, "member@eduardoos.com", http.MethodGet, base+"/branches/member-1", ""))["payload"].(map[string]any))
	branchPayload["reportName"] = "desde-rama"
	edited := firstItem(t, branchPayload)
	edited["incidencia"] = "nueva"
	edited["solucion"] = "rama"
	edited["imagesIncidencia"] = []any{map[string]any{"id": "img1", "url": "/api/ereport/orgs/" + orgID + "/reports/" + reportID + "/images/img1", "mime": "image/png", "name": "a.png"}}
	group := firstItemParent(t, branchPayload)
	group["items"] = []any{}
	groups := branchPayload["sections"].([]any)[0].(map[string]any)["groups"].([]any)
	groups = append(groups, map[string]any{
		"id": "group-moved", "title": "Movido",
		"items": []any{edited, map[string]any{"id": "only-branch", "incidencia": "solo-rama"}},
	})
	branchPayload["sections"].([]any)[0].(map[string]any)["groups"] = groups
	branchPayload["sections"] = append(branchPayload["sections"].([]any), map[string]any{
		"id": "section-b", "title": "Nueva",
		"groups": []any{map[string]any{
			"id": "group-b", "title": "B",
			"items": []any{map[string]any{"id": "item-b", "incidencia": "en-rama"}},
		}},
	})
	raw, _ = json.Marshal(map[string]any{"payload": branchPayload})
	if rec := app.doJSON(t, "member@eduardoos.com", http.MethodPut, base+"/branches/member-1", string(raw)); rec.Code != http.StatusOK {
		t.Fatalf("branch put: %d %s", rec.Code, rec.Body.String())
	}

	mergedRec := app.doJSON(t, "member@eduardoos.com", http.MethodPost, base+"/branches/merge", `{}`)
	if mergedRec.Code != http.StatusOK {
		t.Fatalf("merge: %d %s", mergedRec.Code, mergedRec.Body.String())
	}
	mergedBody := decodeMap(t, mergedRec)
	counts := mergedBody["counts"].(map[string]any)
	if counts["added"].(float64) < 1 || counts["replaced"].(float64) < 1 {
		t.Fatalf("counts: %#v", counts)
	}
	merged := mergedBody["payload"].(map[string]any)
	if merged["reportName"] != "desde-rama" {
		t.Fatalf("merged reportName: %#v", merged["reportName"])
	}
	gotSections := asMapSlice(merged["sections"])
	if asString(gotSections[len(gotSections)-1]["id"]) != "section-b" {
		t.Fatalf("new section not last: %#v", sectionIDs(gotSections))
	}
	var sawMain bool
	for _, sec := range gotSections {
		if asString(sec["id"]) == "section-main" {
			sawMain = true
		}
	}
	if !sawMain {
		t.Fatal("main-only section dropped")
	}
	kept := firstItem(t, merged)
	if kept["incidencia"] != "nueva" || kept["solucion"] != "rama" {
		t.Fatalf("branch edit did not win: %#v", kept)
	}
	if !groupHasItem(t, merged, "group-1", "group-1-item-1") || !groupHasItem(t, merged, "group-1", "only-main") {
		t.Fatal("edited item left group-1 or main-only item disappeared")
	}
	if groupHasItem(t, merged, "group-moved", "group-1-item-1") {
		t.Fatal("edited item was duplicated into the branch group")
	}
	if !groupHasItem(t, merged, "group-moved", "only-branch") {
		t.Fatal("branch-only item was not added")
	}

	storedBranch, err := app.ereport.loadBranchPayload("member-1", orgID, reportID, "member-1")
	if err != nil {
		t.Fatal(err)
	}
	if storedBranch["reportName"] != "desde-rama" || !groupHasItem(t, storedBranch, "group-moved", "group-1-item-1") {
		t.Fatal("merge rewrote the branch")
	}
	if groupHasItem(t, storedBranch, "group-1", "only-main") || groupHasItem(t, storedBranch, "group-1", "group-1-item-1") {
		t.Fatal("merge copied main into the branch")
	}

	history := decodeMap(t, app.doJSON(t, "member@eduardoos.com", http.MethodGet, base+"/history", ""))
	cards := history["items"].([]any)
	if len(cards) == 0 || cards[0].(map[string]any)["source"] != "antes de fusionar rama" {
		t.Fatalf("history: %#v", cards)
	}
	snapID := cards[0].(map[string]any)["id"].(string)
	snap := decodeMap(t, app.doJSON(t, "member@eduardoos.com", http.MethodGet, base+"/history/"+snapID, ""))
	snapPayload := snap["snapshot"].(map[string]any)["payload"].(map[string]any)
	if snapPayload["reportName"] != "desde-main" {
		t.Fatalf("snapshot is not pre-merge main: %#v", snapPayload["reportName"])
	}

	shared := "/api/ereport/shared/orgs/" + orgID + "/reports/" + reportID + "/branches/merge"
	if rec := app.doJSON(t, "member@eduardoos.com", http.MethodPost, shared, `{}`); rec.Code != http.StatusForbidden {
		t.Fatalf("shared merge: %d %s", rec.Code, rec.Body.String())
	}
	if rec := app.doJSON(t, "admin@eduardoos.com", http.MethodPost, base+"/branches/merge", `{}`); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger merge: %d %s", rec.Code, rec.Body.String())
	}

	member := app.mustUser("member@eduardoos.com")
	now := member.CreatedAt
	if err := app.store.InsertUser(context.Background(), &User{
		ID: "guest-merge", Email: "guest-merge@eduardoos.com", EmailNormalized: "guest-merge@eduardoos.com",
		Username: "guestmerge", UsernameNormalized: "guestmerge", PasswordHash: member.PasswordHash,
		Role: roleUser, Status: statusVerified, EmailVerified: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.grantEntitlement("guest-merge", productEreport); err != nil {
		t.Fatal(err)
	}
	meta, _, err := app.ereport.loadReport("member-1", orgID, reportID)
	if err != nil {
		t.Fatal(err)
	}
	app.writeAccountShare(member, app.mustUser("guest-merge@eduardoos.com"), orgID, reportID, "share-merge", "guest-merge@eduardoos.com", true, meta)
	if rec := app.doJSON(t, "guest-merge@eduardoos.com", http.MethodPost, base+"/branches/merge", `{}`); rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
		t.Fatalf("guest owner merge: %d %s", rec.Code, rec.Body.String())
	}
	if rec := app.doJSON(t, "guest-merge@eduardoos.com", http.MethodPost, shared, `{}`); rec.Code != http.StatusForbidden {
		t.Fatalf("guest shared merge: %d %s", rec.Code, rec.Body.String())
	}
}

func sectionIDs(rows []map[string]any) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, asString(row["id"]))
	}
	return out
}

func firstItemParent(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	sec := payload["sections"].([]any)[0].(map[string]any)
	return sec["groups"].([]any)[0].(map[string]any)
}

func groupHasItem(t *testing.T, payload map[string]any, groupID, itemID string) bool {
	t.Helper()
	for _, sec := range asMapSlice(payload["sections"]) {
		for _, grp := range asMapSlice(sec["groups"]) {
			if asString(grp["id"]) != groupID {
				continue
			}
			for _, it := range asMapSlice(grp["items"]) {
				if asString(it["id"]) == itemID {
					return true
				}
			}
		}
	}
	return false
}
