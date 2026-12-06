package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"

	"school/backend/internal/middleware"
	"school/backend/models"
)

func (api API) listTeachers(w http.ResponseWriter, r *http.Request) {
	items, err := api.queryRecords(r, `SELECT u.id, u.full_name, u.email, u.account_id, u.registration_number, u.role, u.created_at,
 COALESCE(u.mobile_number, '') AS mobile_number, COALESCE(u.teacher_status, ?) AS teacher_status,
 COALESCE((SELECT JSON_ARRAYAGG(JSON_OBJECT('id', s.id, 'name', s.name)) FROM teacher_subjects ts
 JOIN subjects s ON s.id = ts.subject_id WHERE ts.teacher_id = u.id), JSON_ARRAY()) AS subjects
 FROM users u WHERE u.role = ? ORDER BY u.full_name, u.id`, models.TeacherActive, models.Teacher)
	if err != nil {
		internalError(w, err)
		return
	}
	for _, item := range items {
		var subjects []struct {
			ID   uint64 `json:"id"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal([]byte(fmt.Sprint(item["subjects"])), &subjects); err != nil {
			internalError(w, err)
			return
		}
		sort.Slice(subjects, func(i, j int) bool { return subjects[i].Name < subjects[j].Name })
		item["subjects"] = subjects
		item["subject_id"], item["subject_name"] = nil, nil
		if len(subjects) > 0 {
			item["subject_id"], item["subject_name"] = subjects[0].ID, subjects[0].Name
		}
	}
	middleware.Write(w, http.StatusOK, items, "")
}

func saveTeacherSubjects(w http.ResponseWriter, r *http.Request, tx *sql.Tx, teacherID uint64, subjects []uint64) bool {
	ctx := r.Context()
	if _, err := tx.ExecContext(ctx, "DELETE FROM teacher_subjects WHERE teacher_id = ?", teacherID); err != nil {
		databaseError(w, err)
		return false
	}
	seen := make(map[uint64]bool, len(subjects))
	for _, subject := range subjects {
		if seen[subject] {
			continue
		}
		seen[subject] = true
		if _, err := tx.ExecContext(ctx, "INSERT INTO teacher_subjects (teacher_id, subject_id) VALUES (?, ?)", teacherID, subject); err != nil {
			databaseError(w, err)
			return false
		}
	}
	if err := tx.Commit(); err != nil {
		internalError(w, err)
		return false
	}
	return true
}
