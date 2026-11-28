package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	colEoschoolHomeworkInk = "eoschool_homework_ink"
	homeworkInkMaxBytes    = 200_000
)

// EoschoolHomeworkInk is the drawing SVG for one landscape sheet.
// The printed background is rendered on read and is not stored.
type EoschoolHomeworkInk struct {
	ID          string    `json:"id" bson:"id"`
	OwnerUserID string    `json:"ownerUserId" bson:"owner_user_id"`
	StudentKey  string    `json:"studentKey" bson:"student_key"`
	PlanDay     int       `json:"planDay" bson:"plan_day"`
	SectionID   string    `json:"sectionId" bson:"section_id"`
	SheetIndex  int       `json:"sheet" bson:"sheet_index"`
	SVG         string    `json:"svg" bson:"svg"`
	UpdatedAt   time.Time `json:"updatedAt" bson:"updated_at"`
}

type EoschoolHomeworkInkStore interface {
	List(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string) ([]EoschoolHomeworkInk, error)
	Upsert(ctx context.Context, ink EoschoolHomeworkInk) (EoschoolHomeworkInk, error)
}

func newEoschoolHomeworkInkStore(store DataStore) EoschoolHomeworkInkStore {
	if s, ok := store.(*mongoStore); ok && s != nil && s.db != nil {
		return &mongoEoschoolHomeworkInkStore{col: s.db.Collection(colEoschoolHomeworkInk)}
	}
	return newMemoryEoschoolHomeworkInkStore()
}

func homeworkInkKey(owner, student string, planDay int, section string, sheet int) string {
	return strings.Join([]string{owner, student, itoa(planDay), section, itoa(sheet)}, "|")
}

func validHomeworkInkSVG(raw string) bool {
	svg := strings.TrimSpace(raw)
	if svg == "" || len(svg) > homeworkInkMaxBytes {
		return false
	}
	lower := strings.ToLower(svg)
	if !strings.HasPrefix(lower, "<svg") || !strings.Contains(lower, "</svg>") {
		return false
	}
	for _, bad := range []string{"<script", "javascript:", "onload=", "onerror=", "<foreignobject", "<iframe", "<image", "<use"} {
		if strings.Contains(lower, bad) {
			return false
		}
	}
	return true
}

type memoryEoschoolHomeworkInkStore struct {
	mu   sync.Mutex
	rows map[string]EoschoolHomeworkInk
}

func newMemoryEoschoolHomeworkInkStore() *memoryEoschoolHomeworkInkStore {
	return &memoryEoschoolHomeworkInkStore{rows: map[string]EoschoolHomeworkInk{}}
}

func (s *memoryEoschoolHomeworkInkStore) List(_ context.Context, ownerUserID, studentKey string, planDay int, sectionID string) ([]EoschoolHomeworkInk, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]EoschoolHomeworkInk, 0)
	for _, row := range s.rows {
		if row.OwnerUserID == ownerUserID && row.StudentKey == studentKey && row.PlanDay == planDay && row.SectionID == sectionID {
			out = append(out, row)
		}
	}
	sortHomeworkInk(out)
	return out, nil
}

func (s *memoryEoschoolHomeworkInkStore) Upsert(_ context.Context, ink EoschoolHomeworkInk) (EoschoolHomeworkInk, error) {
	ink.StudentKey = normalizeEoschoolCurriculumStudentKey(ink.StudentKey)
	ink.UpdatedAt = time.Now().UTC()
	key := homeworkInkKey(ink.OwnerUserID, ink.StudentKey, ink.PlanDay, ink.SectionID, ink.SheetIndex)
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.rows[key]; ok && prev.ID != "" {
		ink.ID = prev.ID
	}
	if ink.ID == "" {
		ink.ID = randomID(16)
	}
	s.rows[key] = ink
	return ink, nil
}

func sortHomeworkInk(rows []EoschoolHomeworkInk) {
	for i := 1; i < len(rows); i++ {
		j := i
		for j > 0 && rows[j].SheetIndex < rows[j-1].SheetIndex {
			rows[j], rows[j-1] = rows[j-1], rows[j]
			j--
		}
	}
}

type mongoEoschoolHomeworkInkStore struct {
	col *mongo.Collection
}

func (s *mongoEoschoolHomeworkInkStore) List(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string) ([]EoschoolHomeworkInk, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	cur, err := s.col.Find(ctx, bson.M{
		"owner_user_id": ownerUserID,
		"student_key":   studentKey,
		"plan_day":      planDay,
		"section_id":    sectionID,
	}, options.Find().SetSort(bson.D{{Key: "sheet_index", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []EoschoolHomeworkInk
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []EoschoolHomeworkInk{}
	}
	return out, nil
}

func (s *mongoEoschoolHomeworkInkStore) Upsert(ctx context.Context, ink EoschoolHomeworkInk) (EoschoolHomeworkInk, error) {
	ink.StudentKey = normalizeEoschoolCurriculumStudentKey(ink.StudentKey)
	ink.UpdatedAt = time.Now().UTC()
	if ink.ID == "" {
		ink.ID = randomID(16)
	}
	filter := bson.M{
		"owner_user_id": ink.OwnerUserID,
		"student_key":   ink.StudentKey,
		"plan_day":      ink.PlanDay,
		"section_id":    ink.SectionID,
		"sheet_index":   ink.SheetIndex,
	}
	var prev EoschoolHomeworkInk
	err := s.col.FindOne(ctx, filter).Decode(&prev)
	if err == nil && prev.ID != "" {
		ink.ID = prev.ID
	} else if err != nil && err != mongo.ErrNoDocuments {
		return ink, err
	}
	_, err = s.col.ReplaceOne(ctx, filter, ink, options.Replace().SetUpsert(true))
	return ink, err
}
