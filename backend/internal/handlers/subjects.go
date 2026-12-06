package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"school/backend/internal/middleware"
	"school/backend/models"
)

const curriculumColumns = `SELECT cs.id, cs.class_id, cs.subject_id, s.name AS subject_name, cs.academic_group, cs.is_optional`
const curriculumJoin = ` FROM class_subjects cs JOIN subjects s ON s.id = cs.subject_id`
const curriculumOrder = ` ORDER BY cs.academic_group IS NOT NULL, s.name, cs.id`

func (api API) curriculumList(w http.ResponseWriter, r *http.Request, query string, args ...any) {
	items, err := api.queryRecords(r, query, args...)
	if err != nil {
		internalError(w, err)
		return
	}
	for _, item := range items {
		item["is_optional"] = fmt.Sprint(item["is_optional"]) == "1"
	}
	middleware.Write(w, http.StatusOK, items, "")
}

func (api API) className(w http.ResponseWriter, r *http.Request, classID uint64) (string, bool) {
	var name string
	err := api.DB.QueryRowContext(r.Context(), "SELECT name FROM classes WHERE id = ?", classID).Scan(&name)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		middleware.Write(w, http.StatusNotFound, nil, "Class not found")
	case err != nil:
		internalError(w, err)
	default:
		return name, true
	}
	return "", false
}

func (api API) SubjectsByClass(w http.ResponseWriter, r *http.Request) {
	classID, ok := optionalID(w, r.URL.Query().Get("class_id"))
	if !ok {
		return
	}
	if classID == 0 {
		badRequest(w, "Select a class")
		return
	}
	name, ok := api.className(w, r, classID)
	if !ok {
		return
	}
	group := r.URL.Query().Get("group")
	grade := models.AdmissionGrade(name)
	if grade >= 9 && !models.ValidAcademicGroup(group) {
		badRequest(w, fmt.Sprintf("Group (Science, Arts, or Commerce) is required for Class %d", grade))
		return
	}
	if grade < 9 {
		group = ""
	}
	api.curriculumList(w, r, curriculumColumns+curriculumJoin+` WHERE cs.class_id = ?
 AND (cs.academic_group IS NULL OR cs.academic_group = ?)`+curriculumOrder, classID, group)
}

func (api API) ClassSubjects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		classID, ok := optionalID(w, r.URL.Query().Get("class_id"))
		if ok {
			api.curriculumList(w, r, curriculumColumns+curriculumJoin+` WHERE (? = 0 OR cs.class_id = ?)`+curriculumOrder, classID, classID)
		}
	case http.MethodDelete:
		id, ok := optionalID(w, r.PathValue("id"))
		if ok {
			result, err := api.DB.ExecContext(ctx, "DELETE FROM class_subjects WHERE id = ?", id)
			mutation(w, result, err, r.Method)
		}
	case http.MethodPost:
		var in struct {
			ClassID    uint64 `json:"class_id"`
			SubjectID  uint64 `json:"subject_id"`
			Group      string `json:"academic_group"`
			IsOptional bool   `json:"is_optional"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		if in.ClassID == 0 || in.SubjectID == 0 {
			badRequest(w, "Select a class and subject")
			return
		}
		name, ok := api.className(w, r, in.ClassID)
		if !ok {
			return
		}
		if in.Group != "" && (models.AdmissionGrade(name) < 9 || !models.ValidAcademicGroup(in.Group)) {
			badRequest(w, "Select a valid group for Class 9 or 10")
			return
		}
		result, err := api.DB.ExecContext(ctx, `INSERT INTO class_subjects (class_id, subject_id, academic_group, is_optional)
 VALUES (?, ?, NULLIF(?, ''), ?)`, in.ClassID, in.SubjectID, in.Group, in.IsOptional)
		mutation(w, result, err, r.Method)
	}
}

func (api API) MySubjects(w http.ResponseWriter, r *http.Request) {
	api.curriculumList(w, r, curriculumColumns+curriculumJoin+`
 JOIN student_profiles p ON p.class_id = cs.class_id
 LEFT JOIN student_admissions a ON a.student_id = p.user_id
 WHERE p.user_id = ? AND (cs.academic_group IS NULL OR cs.academic_group = a.academic_group)`+curriculumOrder, middleware.Current(r).UserID)
}
