package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func installerBody(t *testing.T, filename string, payload []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, mw.FormDataContentType()
}

func postInstaller(t *testing.T, app *App, email, path, filename string, payload []byte) *httptest.ResponseRecorder {
	t.Helper()
	buf, ctype := installerBody(t, filename, payload)
	req, rec := app.authedReq(t, email, http.MethodPost, path, "")
	req.Body = io.NopCloser(bytes.NewReader(buf.Bytes()))
	req.Header.Set("Content-Type", ctype)
	req.ContentLength = int64(buf.Len())
	app.Handler().ServeHTTP(rec, req)
	return rec
}

func TestInstallerDisplayNameStripsTraversal(t *testing.T) {
	name, ok := installerDisplayName(`..\..\secret.msi`)
	if !ok || name != "secret.msi" || strings.Contains(name, "..") {
		t.Fatalf("display name: %q ok=%v", name, ok)
	}
	if _, ok := installerDisplayName("notes.txt"); ok {
		t.Fatal("txt accepted")
	}
}

func TestEreportInstallerAdminUploadAndAccess(t *testing.T) {
	app := newTestApp(false)
	created := app.doJSON(t, "admin@eduardoos.com", http.MethodPost, "/api/ereport/orgs", `{"name":"Inst","firstReportName":"Desk"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	body := decodeMap(t, created)
	orgID := body["org"].(map[string]any)["id"].(string)
	reportID := body["report"].(map[string]any)["id"].(string)
	base := "/api/ereport/orgs/" + orgID + "/reports/" + reportID + "/installer"

	_ = app.grantEntitlement("member-1", productEreport)
	denied := postInstaller(t, app, "member@eduardoos.com", base, "setup.msi", append(append([]byte{}, ereportInstallerMagic...), []byte("x")...))
	if denied.Code != http.StatusForbidden {
		t.Fatalf("member upload: %d %s", denied.Code, denied.Body.String())
	}

	html := postInstaller(t, app, "admin@eduardoos.com", base, "page.msi", []byte("<!doctype html><script>alert(1)</script>"))
	if html.Code != http.StatusBadRequest {
		t.Fatalf("html: %d %s", html.Code, html.Body.String())
	}
	exe := append([]byte{0x4d, 0x5a}, bytes.Repeat([]byte{0}, 32)...)
	mz := postInstaller(t, app, "admin@eduardoos.com", base, "app.msi", exe)
	if mz.Code != http.StatusBadRequest {
		t.Fatalf("exe: %d %s", mz.Code, mz.Body.String())
	}
	txt := postInstaller(t, app, "admin@eduardoos.com", base, "notes.txt", append(append([]byte{}, ereportInstallerMagic...), []byte("x")...))
	if txt.Code != http.StatusBadRequest {
		t.Fatalf("txt: %d %s", txt.Code, txt.Body.String())
	}

	payload := append(append([]byte{}, ereportInstallerMagic...), []byte("installer-bytes")...)
	up := postInstaller(t, app, "admin@eduardoos.com", base, `..\..\secret.msi`, payload)
	if up.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", up.Code, up.Body.String())
	}
	if strings.Contains(up.Body.String(), app.cfg.EreportMediaRoot) || strings.Contains(up.Body.String(), `..`) {
		t.Fatalf("upload leaked path: %s", up.Body.String())
	}
	uploaded := decodeMap(t, up)
	if uploaded["name"] != "secret.msi" || uploaded["available"] != true {
		t.Fatalf("upload meta: %v", uploaded)
	}

	meta := app.doJSON(t, "admin@eduardoos.com", http.MethodGet, base, "")
	if meta.Code != http.StatusOK || decodeMap(t, meta)["available"] != true {
		t.Fatalf("meta: %d %s", meta.Code, meta.Body.String())
	}
	file := app.doJSON(t, "admin@eduardoos.com", http.MethodGet, base+"/file", "")
	if file.Code != http.StatusOK {
		t.Fatalf("file: %d %s", file.Code, file.Body.String())
	}
	if !bytes.Equal(file.Body.Bytes(), payload) {
		t.Fatal("downloaded bytes differ")
	}
	if !strings.Contains(file.Header().Get("Content-Disposition"), "secret.msi") {
		t.Fatalf("disposition: %s", file.Header().Get("Content-Disposition"))
	}
	if file.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff")
	}
	if strings.Contains(file.Body.String(), app.cfg.EreportMediaRoot) {
		t.Fatal("file body leaked a path")
	}

	stranger := app.doJSON(t, "member@eduardoos.com", http.MethodGet, base+"/file", "")
	if stranger.Code != http.StatusNotFound {
		t.Fatalf("stranger: %d %s", stranger.Code, stranger.Body.String())
	}

	now := time.Now().UTC()
	member := app.mustUser("member@eduardoos.com")
	if err := app.store.InsertUser(context.Background(), &User{
		ID: "guest-1", Email: "guest@eduardoos.com", EmailNormalized: "guest@eduardoos.com",
		Username: "guest", UsernameNormalized: "guest", PasswordHash: member.PasswordHash,
		Role: roleUser, Status: statusVerified, EmailVerified: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.grantEntitlement("guest-1", productEreport); err != nil {
		t.Fatal(err)
	}
	owner := app.mustUser("admin@eduardoos.com")
	reportMeta, _, err := app.ereport.loadReport(owner.ID, orgID, reportID)
	if err != nil {
		t.Fatal(err)
	}
	app.writeAccountShare(owner, app.mustUser("guest@eduardoos.com"), orgID, reportID, "share-msi", "guest@eduardoos.com", false, reportMeta)
	shared := "/api/ereport/shared/orgs/" + orgID + "/reports/" + reportID + "/installer"
	guestMeta := app.doJSON(t, "guest@eduardoos.com", http.MethodGet, shared, "")
	if guestMeta.Code != http.StatusOK || decodeMap(t, guestMeta)["name"] != "secret.msi" {
		t.Fatalf("guest meta: %d %s", guestMeta.Code, guestMeta.Body.String())
	}
	guestFile := app.doJSON(t, "guest@eduardoos.com", http.MethodGet, shared+"/file", "")
	if guestFile.Code != http.StatusOK || !bytes.Equal(guestFile.Body.Bytes(), payload) {
		t.Fatalf("guest file: %d len %d", guestFile.Code, guestFile.Body.Len())
	}

	invRec := app.doJSON(t, "admin@eduardoos.com", http.MethodPost, "/api/ereport/orgs/"+orgID+"/reports/"+reportID+"/invites",
		`{"emails":["a@example.com"],"durationHours":24,"message":"inst"}`)
	if invRec.Code != http.StatusCreated {
		t.Fatalf("invite: %d %s", invRec.Code, invRec.Body.String())
	}
	invBody := decodeMap(t, invRec)
	hash := invBody["hash"].(string)
	inviteID := invBody["invite"].(map[string]any)["id"].(string)
	seed := httptest.NewRecorder()
	csrfReq := httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil)
	app.Handler().ServeHTTP(seed, csrfReq)
	var csrfBody map[string]string
	if err := json.Unmarshal(seed.Body.Bytes(), &csrfBody); err != nil {
		t.Fatal(err)
	}
	claim := httptest.NewRequest(http.MethodPost, "/api/ereport/invites/"+inviteID+"/claim", strings.NewReader(`{"t":"`+hash+`"}`))
	claim.Header.Set("Content-Type", "application/json")
	claim.Header.Set("Origin", app.cfg.AllowedOrigins[0])
	claim.Header.Set("X-CSRF-Token", csrfBody["csrf"])
	copyCookies(claim, seed)
	claimRec := httptest.NewRecorder()
	app.Handler().ServeHTTP(claimRec, claim)
	if claimRec.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", claimRec.Code, claimRec.Body.String())
	}
	anon := httptest.NewRequest(http.MethodGet, "/api/ereport/invite-session/reports/"+reportID+"/installer/file", nil)
	anonRec := httptest.NewRecorder()
	app.Handler().ServeHTTP(anonRec, anon)
	if anonRec.Code != http.StatusUnauthorized {
		t.Fatalf("anon invite download: %d", anonRec.Code)
	}
	got := httptest.NewRequest(http.MethodGet, "/api/ereport/invite-session/reports/"+reportID+"/installer/file", nil)
	copyCookies(got, claimRec)
	gotRec := httptest.NewRecorder()
	app.Handler().ServeHTTP(gotRec, got)
	if gotRec.Code != http.StatusOK || !bytes.Equal(gotRec.Body.Bytes(), payload) {
		t.Fatalf("invite download: %d len %d", gotRec.Code, gotRec.Body.Len())
	}

	replaced := append(append([]byte{}, ereportInstallerMagic...), []byte("replaced")...)
	again := postInstaller(t, app, "admin@eduardoos.com", base, "next.msi", replaced)
	if again.Code != http.StatusCreated {
		t.Fatalf("replace: %d %s", again.Code, again.Body.String())
	}
	file2 := app.doJSON(t, "admin@eduardoos.com", http.MethodGet, base+"/file", "")
	if !bytes.Equal(file2.Body.Bytes(), replaced) || !strings.Contains(file2.Header().Get("Content-Disposition"), "next.msi") {
		t.Fatal("replace did not swap the stored installer")
	}

	var msiCount int
	_ = filepath.WalkDir(app.cfg.EreportMediaRoot, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(path), ".msi") {
			msiCount++
			if filepath.Base(path) != ereportInstallerFile {
				t.Fatalf("unexpected installer name on disk: %s", filepath.Base(path))
			}
		}
		return nil
	})
	if msiCount != 1 {
		t.Fatalf("msi files on disk: %d", msiCount)
	}
}

func TestEreportInstallerRejectsOversize(t *testing.T) {
	app := newTestApp(false)
	app.cfg.EreportMaxInstallerBytes = int64(len(ereportInstallerMagic) + 4)
	created := app.doJSON(t, "admin@eduardoos.com", http.MethodPost, "/api/ereport/orgs", `{"name":"Cap","firstReportName":"Cap"}`)
	body := decodeMap(t, created)
	orgID := body["org"].(map[string]any)["id"].(string)
	reportID := body["report"].(map[string]any)["id"].(string)
	base := "/api/ereport/orgs/" + orgID + "/reports/" + reportID + "/installer"
	payload := append(append([]byte{}, ereportInstallerMagic...), bytes.Repeat([]byte("z"), 8)...)
	rec := postInstaller(t, app, "admin@eduardoos.com", base, "big.msi", payload)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversize: %d %s", rec.Code, rec.Body.String())
	}
	if decodeMap(t, rec)["error"] != "payload_too_large" {
		t.Fatalf("code: %s", rec.Body.String())
	}
	empty := app.doJSON(t, "admin@eduardoos.com", http.MethodGet, base, "")
	if decodeMap(t, empty)["available"] != false {
		t.Fatalf("oversize must not store a file: %s", empty.Body.String())
	}
}
