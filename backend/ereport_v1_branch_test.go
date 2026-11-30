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
	if item["creatorUserId"] != "member-1" || item["snapshot"] != true {
		t.Fatalf("card: %#v", item)
	}
	if strings.Contains(item["creatorLabel"].(string), "@") {
		t.Fatalf("label leaked an email: %#v", item["creatorLabel"])
	}

	missing := v1JSON(t, app, secret, http.MethodGet, v1Base+"/branches/nobody-1", nil)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing branch: %d %s", missing.Code, missing.Body.String())
	}
}
