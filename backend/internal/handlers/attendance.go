package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"school/backend/internal/middleware"
)

func schoolDate() string {
	return time.Now().In(time.FixedZone("Dhaka", 6*60*60)).Format(time.DateOnly)
}

func forbidden(w http.ResponseWriter) {
	middleware.Write(w, http.StatusForbidden, nil, "Access denied")
}

func (api API) FaceProfile(w http.ResponseWriter, r *http.Request) {
	var input struct {
		StudentID  uint64    `json:"student_id"`
		Descriptor []float64 `json:"descriptor"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.StudentID == 0 || len(input.Descriptor) != 128 {
		badRequest(w, "Select a student and capture one face")
		return
	}
	var norm float64
	for _, value := range input.Descriptor {
		norm += value * value
	}
	if norm < 0.01 || norm > 100 {
		badRequest(w, "Invalid face descriptor")
		return
	}
	encoded, err := json.Marshal(input.Descriptor)
	if err != nil {
		badRequest(w, "Invalid face descriptor")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO face_profiles (student_id, descriptor)
 SELECT p.user_id, ? FROM student_profiles p WHERE p.user_id = ?
 AND NOT EXISTS (SELECT 1 FROM attendance_sessions s WHERE s.allocation_id=a.id AND s.school_date=?)
 ON DUPLICATE KEY UPDATE descriptor = ?`, string(encoded), input.StudentID, string(encoded))
	if err != nil {
		databaseError(w, err)
		return
	}
	changed, err := result.RowsAffected()
	if err != nil {
		internalError(w, err)
		return
	}
	if changed == 0 {
		badRequest(w, "Student must be enrolled")
		return
	}
	middleware.Write(w, http.StatusOK, map[string]uint64{"student_id": input.StudentID}, "")
}

const allocationRoster = ` FROM teacher_allocations a
 JOIN student_profiles p ON p.class_id = a.class_id AND p.section_id = a.section_id`

func (api API) AttendanceRoster(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	api.list(w, r, `SELECT p.user_id AS student_id, u.full_name, p.roll_no, f.descriptor,
 IF(t.student_id IS NULL, 0, 1) AS present`+allocationRoster+`
 JOIN users u ON u.id = p.user_id
 LEFT JOIN face_profiles f ON f.student_id = p.user_id
 LEFT JOIN attendance t ON t.allocation_id = a.id AND t.student_id = p.user_id AND t.school_date = ?
 WHERE a.id = ? AND a.teacher_id = ? ORDER BY p.roll_no, u.full_name`,
		schoolDate(), id, middleware.Current(r).UserID)
}

func (api API) RecordAttendance(w http.ResponseWriter, r *http.Request) {
	var input struct {
		AllocationID uint64 `json:"allocation_id"`
		StudentID    uint64 `json:"student_id"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	date := schoolDate()
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO attendance (allocation_id, student_id, school_date)
 SELECT a.id, p.user_id, ?`+allocationRoster+` WHERE a.id = ? AND a.teacher_id = ? AND p.user_id = ?
 AND NOT EXISTS (SELECT 1 FROM attendance_sessions s WHERE s.allocation_id=a.id AND s.school_date=?)
 ON DUPLICATE KEY UPDATE recorded_at = attendance.recorded_at`, date, input.AllocationID, middleware.Current(r).UserID, input.StudentID, date)
	if err != nil {
		databaseError(w, err)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		internalError(w, err)
		return
	}
	if affected == 0 {
		forbidden(w)
		return
	}
	middleware.Write(w, http.StatusOK, map[string]string{"school_date": date}, "")
}
