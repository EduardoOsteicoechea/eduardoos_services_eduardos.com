package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHomeworkInkIsolatedByOwner(t *testing.T) {
	store := newMemoryEoschoolHomeworkInkStore()
	ctx := context.Background()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 279.4 215.9"><path d="M 20 40 L 30 42"/></svg>`
	if _, err := store.Upsert(ctx, EoschoolHomeworkInk{
		OwnerUserID: "owner-a",
		StudentKey:  eoschoolCurriculumDefaultStudentKey,
		PlanDay:     41,
		SectionID:   "mat",
		SheetIndex:  1,
		SVG:         svg,
	}); err != nil {
		t.Fatal(err)
	}
	other, err := store.List(ctx, "owner-b", eoschoolCurriculumDefaultStudentKey, 41, "mat")
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 0 {
		t.Fatalf("other owner saw ink %#v", other)
	}
	own, err := store.List(ctx, "owner-a", eoschoolCurriculumDefaultStudentKey, 41, "mat")
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 1 || own[0].SVG != svg || own[0].SheetIndex != 1 {
		t.Fatalf("reload %#v", own)
	}
}

func TestValidHomeworkInkSVG(t *testing.T) {
	ok := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 279.4 215.9"><path d="M 20 40 L 30 42"/></svg>`
	if !validHomeworkInkSVG(ok) {
		t.Fatal("expected a plain ink svg")
	}
	if validHomeworkInkSVG(`<svg xmlns="http://www.w3.org/2000/svg"><script>bad</script></svg>`) {
		t.Fatal("script must be rejected")
	}
	if validHomeworkInkSVG("not svg") || validHomeworkInkSVG("") {
		t.Fatal("non-svg must be rejected")
	}
}

func TestHomeworkDay41SaveAndReload(t *testing.T) {
	app := newTestApp(false)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 279.4 215.9"><path d="M 20 40 L 40 50"/></svg>`
	body := `{"studentKey":"elias-osteicoechea","planDay":41,"section":"mat","sheet":1,"svg":` + jsonString(svg) + `}`
	req, rec := app.adminPUT(t, "/api/eoschool/curriculum/homework", body)
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put %d %s", rec.Code, rec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/eoschool/curriculum/homework?planDay=41&section=mat&studentKey=elias-osteicoechea", nil)
	for _, cookie := range req.Cookies() {
		getReq.AddCookie(cookie)
	}
	getRec := httptest.NewRecorder()
	app.Handler().ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get %d %s", getRec.Code, getRec.Body.String())
	}
	var view struct {
		Sheets []struct {
			Index         int    `json:"index"`
			BackgroundSVG string `json:"backgroundSvg"`
		} `json:"sheets"`
		Inks []struct {
			Index int    `json:"index"`
			SVG   string `json:"svg"`
		} `json:"inks"`
		MarginMm float64 `json:"marginMm"`
		GutterMm float64 `json:"gutterMm"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.MarginMm != 10 || view.GutterMm != 20 {
		t.Fatalf("geometry %+v", view)
	}
	if len(view.Sheets) < 2 || !strings.Contains(view.Sheets[0].BackgroundSVG, "viewBox") {
		t.Fatalf("sheets %d", len(view.Sheets))
	}
	if len(view.Inks) != 1 || view.Inks[0].Index != 1 || view.Inks[0].SVG != svg {
		t.Fatalf("inks %#v", view.Inks)
	}

	bad, badRec := app.adminPUT(t, "/api/eoschool/curriculum/homework", `{"planDay":41,"section":"mat","sheet":1,"svg":"<svg><script></script></svg>"}`)
	app.Handler().ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("script status %d", badRec.Code)
	}
	missing, missingRec := app.adminPUT(t, "/api/eoschool/curriculum/homework", `{"planDay":41,"section":"eng","sheet":1,"svg":"<svg></svg>"}`)
	app.Handler().ServeHTTP(missingRec, missing)
	if missingRec.Code != http.StatusBadRequest {
		t.Fatalf("english sheet status %d", missingRec.Code)
	}
}

func TestHomeworkSectionListAndLock(t *testing.T) {
	app := newTestApp(false)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 279.4 215.9"><path d="M 20 40 L 40 50"/></svg>`
	body := `{"studentKey":"elias-osteicoechea","planDay":41,"section":"mat","sheet":1,"svg":` + jsonString(svg) + `}`
	put, putRec := app.adminPUT(t, "/api/eoschool/curriculum/homework", body)
	app.Handler().ServeHTTP(putRec, put)
	if putRec.Code != http.StatusOK {
		t.Fatalf("put %d %s", putRec.Code, putRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/eoschool/curriculum/homework?planDay=41&studentKey=elias-osteicoechea", nil)
	for _, cookie := range put.Cookies() {
		listReq.AddCookie(cookie)
	}
	listRec := httptest.NewRecorder()
	app.Handler().ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"id":"mat"`) {
		t.Fatalf("sections %d %s", listRec.Code, listRec.Body.String())
	}

	lockReq := httptest.NewRequest(http.MethodPost, "/api/eoschool/curriculum/homework/lock", strings.NewReader(`{"studentKey":"elias-osteicoechea","planDay":41,"section":"mat","locked":true}`))
	lockReq.Header = put.Header.Clone()
	for _, cookie := range put.Cookies() {
		lockReq.AddCookie(cookie)
	}
	lockRec := httptest.NewRecorder()
	app.Handler().ServeHTTP(lockRec, lockReq)
	if lockRec.Code != http.StatusOK {
		t.Fatalf("lock %d %s", lockRec.Code, lockRec.Body.String())
	}

	again, againRec := app.adminPUT(t, "/api/eoschool/curriculum/homework", body)
	app.Handler().ServeHTTP(againRec, again)
	if againRec.Code != http.StatusConflict {
		t.Fatalf("locked put %d %s", againRec.Code, againRec.Body.String())
	}

	denied, deniedRec := app.memberPOST(t, "/api/eoschool/curriculum/homework/lock", `{"studentKey":"elias-osteicoechea","planDay":41,"section":"mat","locked":false}`)
	app.Handler().ServeHTTP(deniedRec, denied)
	if deniedRec.Code != http.StatusForbidden {
		t.Fatalf("member unlock %d %s", deniedRec.Code, deniedRec.Body.String())
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
