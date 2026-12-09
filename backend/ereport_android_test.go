package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestNormalizeAndroidPackage(t *testing.T) {
	pkg, ok := normalizeAndroidPackage("com.example.app")
	if !ok || pkg != "com.example.app" {
		t.Fatalf("valid package: %q %v", pkg, ok)
	}
	if _, ok := normalizeAndroidPackage("not a package"); ok {
		t.Fatal("expected invalid package")
	}
	if normalizeEreportPurpose("android") != ereportPurposeAndroid {
		t.Fatal("android alias")
	}
	if normalizeEreportPurpose("android_registration") != ereportPurposeAndroid {
		t.Fatal("android purpose")
	}
}

func TestEreportAndroidRegistrationQuickIssue(t *testing.T) {
	app := newTestApp(false)
	_ = app.grantEntitlement("member-1", productEreport)
	_ = app.grantEntitlement("member-1", productAPI)

	created := app.doJSON(t, "member@eduardoos.com", http.MethodPost, "/api/ereport/orgs",
		`{"name":"AndroidOrg","firstReportName":"Android issues","firstReportPurpose":"android_registration"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	body := decodeMap(t, created)
	orgID := body["org"].(map[string]any)["id"].(string)
	reportID := body["report"].(map[string]any)["id"].(string)
	secID, grpID := defaultWebsiteConnectorIDs()

	patch := app.doJSON(t, "member@eduardoos.com", http.MethodPatch,
		"/api/ereport/orgs/"+orgID+"/reports/"+reportID+"/site-connector",
		`{"assign":true,"platform":"android","androidPackage":"com.example.app","sectionId":"`+secID+`","groupId":"`+grpID+`"}`)
	if patch.Code != http.StatusOK {
		t.Fatalf("patch android: %d %s", patch.Code, patch.Body.String())
	}
	meta := decodeMap(t, patch)["meta"].(map[string]any)
	if meta["purpose"] != ereportPurposeAndroid || meta["androidPackage"] != "com.example.app" {
		t.Fatalf("meta: %#v", meta)
	}

	access := app.doJSON(t, "member@eduardoos.com", http.MethodGet, "/api/ereport/access", "")
	if access.Code != http.StatusOK {
		t.Fatalf("access: %d %s", access.Code, access.Body.String())
	}
	regs, _ := decodeMap(t, access)["androidRegistrations"].([]any)
	if len(regs) != 1 {
		t.Fatalf("androidRegistrations: %#v", decodeMap(t, access)["androidRegistrations"])
	}

	keyRec := app.doJSON(t, "member@eduardoos.com", http.MethodPost, "/api/apikeys", `{"label":"android"}`)
	if keyRec.Code != http.StatusCreated {
		t.Fatalf("apikey: %d %s", keyRec.Code, keyRec.Body.String())
	}
	secret := decodeMap(t, keyRec)["key"].(string)

	badBody, _ := json.Marshal(map[string]any{
		"orgId": orgID, "reportId": reportID,
		"nombre": "Crash", "androidPackage": "com.other.app",
	})
	bad := v1JSON(t, app, secret, http.MethodPost, "/api/v1/ereport/embed/quick-issue", badBody)
	if bad.Code != http.StatusForbidden {
		t.Fatalf("wrong package should 403, got %d %s", bad.Code, bad.Body.String())
	}

	okBody, _ := json.Marshal(map[string]any{
		"orgId": orgID, "reportId": reportID,
		"nombre": "Crash on launch", "incidencia": "Opens then closes.",
		"androidPackage": "com.example.app",
		"imagesIncidencia": []any{
			map[string]any{"id": "img1", "url": "/shot.png", "mime": "image/png", "name": "shot.png"},
		},
	})
	ok := v1JSON(t, app, secret, http.MethodPost, "/api/v1/ereport/embed/quick-issue", okBody)
	if ok.Code != http.StatusCreated {
		t.Fatalf("quick-issue: %d %s", ok.Code, ok.Body.String())
	}
	node := decodeMap(t, ok)["node"].(map[string]any)
	if node["nombre"] != "Crash on launch" {
		t.Fatalf("nombre: %#v", node["nombre"])
	}
	imgs, _ := node["imagesIncidencia"].([]any)
	if len(imgs) != 1 {
		t.Fatalf("images: %#v", node["imagesIncidencia"])
	}
}
