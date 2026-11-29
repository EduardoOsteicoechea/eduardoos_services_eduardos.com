package pdf

import (
	"math"
	"strings"
	"testing"
)

func TestHomeworkColumnsMarginAndGutter(t *testing.T) {
	cols := HomeworkColumns()
	if len(cols) != 2 {
		t.Fatalf("columns %d", len(cols))
	}
	left, right := cols[0], cols[1]
	if math.Abs(left.X-HomeworkMarginMm) > 0.01 || math.Abs(left.Y-HomeworkMarginMm) > 0.01 {
		t.Fatalf("left origin %+v", left)
	}
	if math.Abs(left.W-119.7) > 0.05 {
		t.Fatalf("column width %v", left.W)
	}
	gap := right.X - (left.X + left.W)
	if math.Abs(gap-HomeworkGutterMm) > 0.05 {
		t.Fatalf("center gap %v", gap)
	}
	if math.Abs((right.X+right.W)-(HomeworkPageWidthMm-HomeworkMarginMm)) > 0.05 {
		t.Fatalf("right edge %+v", right)
	}
	if math.Abs((left.Y+left.H)-(HomeworkPageHeightMm-HomeworkMarginMm)) > 0.05 {
		t.Fatalf("bottom %+v", left)
	}
}

func TestHomeworkInkAllowedRejectsMarginAndCenter(t *testing.T) {
	cols := HomeworkColumns()
	left := cols[0]
	if !HomeworkInkAllowed(left.X+1, left.Y+1) {
		t.Fatal("expected ink inside the left column")
	}
	if !HomeworkInkAllowed(cols[1].X+cols[1].W, cols[1].Y+cols[1].H) {
		t.Fatal("expected the right column edge to accept ink")
	}
	if HomeworkInkAllowed(5, 100) {
		t.Fatal("outer margin accepted ink")
	}
	if HomeworkInkAllowed(left.X+1, 5) {
		t.Fatal("top margin accepted ink")
	}
	if HomeworkInkAllowed(left.X+1, HomeworkPageHeightMm-5) {
		t.Fatal("bottom margin accepted ink")
	}
	centerX := left.X + left.W + HomeworkGutterMm/2
	if HomeworkInkAllowed(centerX, 100) {
		t.Fatal("center gap accepted ink")
	}
	if HomeworkInkAllowed(HomeworkPageWidthMm-5, 100) {
		t.Fatal("right margin accepted ink")
	}
}

func TestHomeworkDay41Sheets(t *testing.T) {
	ids := HomeworkSectionIDs(41)
	want := []string{"bib", "len", "cie", "mat", "ia"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("sections %v", ids)
	}
	if pages, ok := HomeworkSectionSVGs(41, "eng"); ok || len(pages) != 0 {
		t.Fatal("english has no day 41 sheet")
	}
	if pages, ok := HomeworkSectionSVGs(40, "mat"); ok || len(pages) != 0 {
		t.Fatal("day 40 is not this canvas")
	}
	for _, id := range want {
		pages, ok := HomeworkSectionSVGs(41, id)
		if !ok || len(pages) < 2 {
			t.Fatalf("%s pages %d ok %v", id, len(pages), ok)
		}
		for i, svg := range pages {
			if !strings.Contains(svg, `viewBox="0 0 279.40 215.90"`) {
				t.Fatalf("%s sheet %d missing page box", id, i+1)
			}
			if strings.Count(svg, `stroke="#111111" stroke-width="0.25"`) < 2 {
				t.Fatalf("%s sheet %d missing both column frames", id, i+1)
			}
			if !strings.Contains(svg, "<text ") || !strings.Contains(svg, "</svg>") {
				t.Fatalf("%s sheet %d is not a task svg", id, i+1)
			}
		}
	}
}

func TestHomeworkWeek9Sheets(t *testing.T) {
	cases := map[int]string{
		42: "bib,len,ide,mat,ia",
		43: "bib,len,cie,mat,ia",
		44: "bib,len,ide,mat,ia",
		45: "bib,len,ide,cie,mat,ia",
	}
	for day, want := range cases {
		ids := HomeworkSectionIDs(day)
		if strings.Join(ids, ",") != want {
			t.Fatalf("day %d sections %v", day, ids)
		}
		if pages, ok := HomeworkSectionSVGs(day, "eng"); ok || len(pages) != 0 {
			t.Fatalf("day %d english has a sheet", day)
		}
		for _, id := range ids {
			pages, ok := HomeworkSectionSVGs(day, id)
			if !ok || len(pages) < 2 {
				t.Fatalf("day %d %s pages %d ok %v", day, id, len(pages), ok)
			}
		}
	}
	if pages, ok := HomeworkSectionSVGs(42, "cie"); ok || len(pages) != 0 {
		t.Fatal("day 42 has no science sheet")
	}
	if pages, ok := HomeworkSectionSVGs(46, "bib"); ok || len(pages) != 0 {
		t.Fatal("week 10 has no canvas yet")
	}
}
