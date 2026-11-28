package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/EduardoOsteicoechea/eduardoos_services_eduardos.com/pkg/pdf"
)

type homeworkInkPut struct {
	StudentKey string `json:"studentKey"`
	PlanDay    int    `json:"planDay"`
	Section    string `json:"section"`
	Sheet      int    `json:"sheet"`
	SVG        string `json:"svg"`
}

func homeworkSheetCount(planDay int, section string) int {
	pages, ok := pdf.HomeworkSectionSVGs(planDay, section)
	if !ok {
		return 0
	}
	return len(pages)
}

func (a *App) getEoschoolHomeworkHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	planDay, section, ok := homeworkQuery(r)
	if !ok {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	a.mustLogf(r, "curriculum.homework.get", "day", planDay, "section", section)
	writeJSON(w, http.StatusOK, a.homeworkView(r, ownerID, studentKey, planDay, section))
}

func (a *App) putEoschoolHomeworkHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, homeworkInkMaxBytes+4096))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body homeworkInkPut
	if err := json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] || body.Sheet < 1 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if body.Sheet > homeworkSheetCount(body.PlanDay, section) || !validHomeworkInkSVG(body.SVG) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	saved, err := a.homeworkInk.Upsert(r.Context(), EoschoolHomeworkInk{
		OwnerUserID: ownerID,
		StudentKey:  studentKey,
		PlanDay:     body.PlanDay,
		SectionID:   section,
		SheetIndex:  body.Sheet,
		SVG:         strings.TrimSpace(body.SVG),
	})
	if err != nil {
		a.mustLogf(r, "curriculum.homework.put.error", "err", err.Error())
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "curriculum_homework_ink", "ok", user.ID)
	a.mustLogf(r, "curriculum.homework.put", "day", body.PlanDay, "section", section, "sheet", body.Sheet, "bytes", len(saved.SVG))
	writeJSON(w, http.StatusOK, map[string]any{
		"sheet": saved.SheetIndex,
		"svg":   saved.SVG,
	})
}

func homeworkQuery(r *http.Request) (int, string, bool) {
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if err != nil || planDay < 1 || planDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		return 0, "", false
	}
	return planDay, section, true
}

func (a *App) homeworkView(r *http.Request, ownerID, studentKey string, planDay int, section string) map[string]any {
	pages, _ := pdf.HomeworkSectionSVGs(planDay, section)
	sheets := make([]map[string]any, 0, len(pages))
	for i, svg := range pages {
		sheets = append(sheets, map[string]any{"index": i + 1, "backgroundSvg": svg})
	}
	inks := []map[string]any{}
	if a.homeworkInk != nil {
		rows, err := a.homeworkInk.List(r.Context(), ownerID, studentKey, planDay, section)
		if err != nil {
			a.mustLogf(r, "curriculum.homework.list.error", "err", err.Error())
		} else {
			for _, row := range rows {
				if !validHomeworkInkSVG(row.SVG) {
					continue
				}
				inks = append(inks, map[string]any{"index": row.SheetIndex, "svg": row.SVG})
			}
		}
	}
	cols := pdf.HomeworkColumns()
	columns := make([]map[string]any, 0, len(cols))
	for _, col := range cols {
		columns = append(columns, map[string]any{"x": col.X, "y": col.Y, "w": col.W, "h": col.H})
	}
	return map[string]any{
		"planDay":      planDay,
		"section":      section,
		"pageWidthMm":  pdf.HomeworkPageWidthMm,
		"pageHeightMm": pdf.HomeworkPageHeightMm,
		"marginMm":     pdf.HomeworkMarginMm,
		"gutterMm":     pdf.HomeworkGutterMm,
		"columns":      columns,
		"sheets":       sheets,
		"inks":         inks,
	}
}
