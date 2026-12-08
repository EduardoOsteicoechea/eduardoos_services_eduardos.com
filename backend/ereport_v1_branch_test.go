package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestEreportV1BranchSnapshotStaysPut(t *testing.T) {
	app := newTestApp(false)
	_ = app.grantEntitlement("member-1", productEreport)
	_ = app.grantEntitlement("member-1", productAPI)
	created := app.doJSON(t, "member@eduardoos.com", http.MethodPost, "/api/ereport/orgs", `{"name":"Branches","firstReportName":"Base"}`)
	body := decodeMap(t, created)
	orgID := body["org"].(map[string]any)["id"].(string)
	reportID := body["report"].(map[string]any)["id"].(string)
	base := "/api/ereport/orgs/" + orgID + "/reports/" + reportID
	v1Base := "/api/v1/ereport/orgs/" + orgID + "/reports/" + reportID

	keyRec := app.doJSON(t, "member@eduardoos.com", http.MethodPost, "/api/apikeys", `{"label":"branches"}`)
	if keyRec.Code != http.StatusCreated {
		t.Fatalf("apikey: %d %s", keyRec.Code, keyRec.Body.String())
	}
	secret := decodeMap(t, keyRec)["key"].(string)

	current := decodeMap(t, app.doJSON(t, "member@eduardoos.com", http.MethodGet, base, ""))
	payload := current["payload"].(map[string]any)
	payload["reportName"] = "antes"
	raw, _ := json.Marshal(map[string]any{"payload": payload})
	seed := app.doJSON(t, "member@eduardoos.com", http.MethodPut, base, string(raw))
	if seed.Code != http.StatusOK {
		t.Fatalf("seed main: %d %s", seed.Code, seed.Body.String())
	}

	empty, _ := json.Marshal(map[string]any{})
	first := v1JSON(t, app, secret, http.MethodPost, v1Base+"/branches", empty)
	if first.Code != http.StatusCreated {
		t.Fatalf("create snapshot: %d %s", first.Code, first.Body.String())
	}
	firstBody := decodeMap(t, first)
	if firstBody["created"] != true || firstBody["source"] != "branch" || firstBody["snapshot"] != true {
		t.Fatalf("create flags: %#v", firstBody)
	}
	if firstBody["payload"].(map[string]any)["reportName"] != "antes" {
		t.Fatalf("snapshot name: %#v", firstBody["payload"])
	}
	view, _ := firstBody["viewUrl"].(string)
	if !strings.Contains(view, "branchUser=member-1") {
		t.Fatalf("viewUrl: %s", view)
	}

	mainAgain := decodeMap(t, app.doJSON(t, "member@eduardoos.com", http.MethodGet, base, ""))
	mainPayload := mainAgain["payload"].(map[string]any)
	mainPayload["reportName"] = "despues"
	raw, _ = json.Marshal(map[string]any{"payload": mainPayload, "tema": "despues"})
	mainPut := app.doJSON(t, "member@eduardoos.com", http.MethodPut, base, string(raw))
	if mainPut.Code != http.StatusOK {
		t.Fatalf("main put: %d %s", mainPut.Code, mainPut.Body.String())
	}

	got := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/member-1", nil)
	if got.Code != http.StatusOK {
		t.Fatalf("get branch: %d %s", got.Code, got.Body.String())
	}
	if decodeMap(t, got)["payload"].(map[string]any)["reportName"] != "antes" {
		t.Fatal("main edit changed the branch snapshot")
	}
	live := v1JSON(t, app, secret, http.MethodGet, v1Base, nil)
	if decodeMap(t, live)["payload"].(map[string]any)["reportName"] != "despues" {
		t.Fatal("main report did not keep the later edit")
	}

	again := v1JSON(t, app, secret, http.MethodPost, v1Base+"/branches", empty)
	if again.Code != http.StatusOK {
		t.Fatalf("second snapshot: %d %s", again.Code, again.Body.String())
	}
	againBody := decodeMap(t, again)
	if againBody["created"] != false {
		t.Fatal("second create refreshed the snapshot")
	}
	if againBody["payload"].(map[string]any)["reportName"] != "antes" {
		t.Fatal("second create copied the live main report")
	}

	list := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	listBody := decodeMap(t, list)
	if listBody["count"] != float64(1) {
		t.Fatalf("count: %#v", listBody["count"])
	}
	item := listBody["items"].([]any)[0].(map[string]any)
	if item["branchId"] != "member-1" || item["creatorUserId"] != "member-1" || item["snapshot"] != true {
		t.Fatalf("card: %#v", item)
	}
	if strings.Contains(item["creatorLabel"].(string), "@") {
		t.Fatalf("label leaked an email: %#v", item["creatorLabel"])
	}

	missing := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/nobody-1", nil)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing branch: %d %s", missing.Code, missing.Body.String())
	}

	mainRef := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/main", nil)
	if mainRef.Code != http.StatusOK {
		t.Fatalf("get main: %d %s", mainRef.Code, mainRef.Body.String())
	}
	mainBody := decodeMap(t, mainRef)
	if mainBody["source"] != "main" || mainBody["snapshot"] != false {
		t.Fatalf("main flags: %#v", mainBody)
	}
	if mainBody["payload"].(map[string]any)["reportName"] != "despues" {
		t.Fatal("branches/main did not return the live report")
	}
	card, _ := mainBody["branch"].(map[string]any)
	if card["branchId"] != "main" {
		t.Fatalf("main card: %#v", card)
	}
}

func TestEreportV1BranchCompareDoesNotWrite(t *testing.T) {
	app := newTestApp(false)
	_ = app.grantEntitlement("member-1", productEreport)
	_ = app.grantEntitlement("member-1", productAPI)
	created := app.doJSON(t, "member@eduardoos.com", http.MethodPost, "/api/ereport/orgs", `{"name":"Compare","firstReportName":"Base"}`)
	body := decodeMap(t, created)
	orgID := body["org"].(map[string]any)["id"].(string)
	reportID := body["report"].(map[string]any)["id"].(string)
	base := "/api/ereport/orgs/" + orgID + "/reports/" + reportID
	v1Base := "/api/v1/ereport/orgs/" + orgID + "/reports/" + reportID

	keyRec := app.doJSON(t, "member@eduardoos.com", http.MethodPost, "/api/apikeys", `{"label":"compare"}`)
	secret := decodeMap(t, keyRec)["key"].(string)

	current := decodeMap(t, app.doJSON(t, "member@eduardoos.com", http.MethodGet, base, ""))
	payload := current["payload"].(map[string]any)
	setFirstIncidencia(t, payload, "en-snapshot")
	raw, _ := json.Marshal(map[string]any{"payload": payload})
	if rec := app.doJSON(t, "member@eduardoos.com", http.MethodPut, base, string(raw)); rec.Code != http.StatusOK {
		t.Fatalf("seed: %d %s", rec.Code, rec.Body.String())
	}
	empty, _ := json.Marshal(map[string]any{})
	if rec := v1JSON(t, app, secret, http.MethodPost, v1Base+"/branches", empty); rec.Code != http.StatusCreated {
		t.Fatalf("snapshot: %d %s", rec.Code, rec.Body.String())
	}

	live := decodeMap(t, app.doJSON(t, "member@eduardoos.com", http.MethodGet, base, ""))
	livePayload := live["payload"].(map[string]any)
	setFirstIncidencia(t, livePayload, "en-principal")
	livePayload["reportName"] = "principal"
	raw, _ = json.Marshal(map[string]any{"payload": livePayload})
	if rec := app.doJSON(t, "member@eduardoos.com", http.MethodPut, base, string(raw)); rec.Code != http.StatusOK {
		t.Fatalf("main edit: %d %s", rec.Code, rec.Body.String())
	}

	compared := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/compare?left=member-1&right=main", nil)
	if compared.Code != http.StatusOK {
		t.Fatalf("compare: %d %s", compared.Code, compared.Body.String())
	}
	diff := decodeMap(t, compared)
	if diff["merge"] != false {
		t.Fatal("compare offered a merge")
	}
	counts := diff["counts"].(map[string]any)
	if counts["changed"] != float64(1) || counts["onlyLeft"] != float64(0) || counts["onlyRight"] != float64(0) {
		t.Fatalf("counts: %#v", counts)
	}
	change := diff["changed"].([]any)[0].(map[string]any)
	if change["left"].(map[string]any)["incidencia"] != "en-snapshot" || change["right"].(map[string]any)["incidencia"] != "en-principal" {
		t.Fatalf("item diff: %#v", change)
	}
	reportChanges := diff["reportChanges"].([]any)
	if len(reportChanges) != 1 || reportChanges[0].(map[string]any)["field"] != "reportName" {
		t.Fatalf("report changes: %#v", reportChanges)
	}

	branchAfter := decodeMap(t, v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/member-1", nil))
	branchPayload := branchAfter["payload"].(map[string]any)
	if branchPayload["reportName"] == "principal" {
		t.Fatal("compare wrote the branch")
	}
	if firstItem(t, branchPayload)["incidencia"] != "en-snapshot" {
		t.Fatal("compare changed the snapshot issue")
	}

	same := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/compare?left=main&right=main", nil)
	sameCounts := decodeMap(t, same)["counts"].(map[string]any)
	if sameCounts["changed"] != float64(0) || sameCounts["onlyLeft"] != float64(0) {
		t.Fatalf("main vs main: %#v", sameCounts)
	}
	if bad := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/compare?left=member-1", nil); bad.Code != http.StatusBadRequest {
		t.Fatalf("missing side: %d", bad.Code)
	}
	if missing := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/compare?left=nobody-1&right=main", nil); missing.Code != http.StatusNotFound {
		t.Fatalf("unknown branch: %d %s", missing.Code, missing.Body.String())
	}
}
