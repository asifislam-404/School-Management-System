package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"school/backend/models"
	"strings"

	"school/backend/internal/middleware"
)

func (api API) AttendanceSessions(w http.ResponseWriter, r *http.Request) {
	teacher := middleware.Current(r).UserID
	ctx := r.Context()
	if r.Method == http.MethodGet {
		id, ok := optionalID(w, r.URL.Query().Get("allocation_id"))
		if !ok {
			return
		}
		api.list(w, r, `SELECT t.id,t.allocation_id,DATE_FORMAT(t.school_date,'%Y-%m-%d') AS school_date,t.started_at,t.closed_at
  FROM attendance_sessions t JOIN teacher_allocations a ON a.id=t.allocation_id
  WHERE a.teacher_id=? AND (?=0 OR a.id=?) ORDER BY t.school_date DESC,t.id DESC`, teacher, id, id)
		return
	}
	var in struct {
		Allocation uint64 `json:"allocation_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	tx, err := api.DB.BeginTx(ctx, nil)
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	date := schoolDate()
	result, err := tx.ExecContext(ctx, `INSERT INTO attendance_sessions (allocation_id,school_date)
 SELECT id,? FROM teacher_allocations WHERE id=? AND teacher_id=?`, date, in.Allocation, teacher)
	if err != nil {
		databaseError(w, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		internalError(w, err)
		return
	}
	if count == 0 {
		forbidden(w)
		return
	}
	id, err := result.LastInsertId()
	if err != nil {
		internalError(w, err)
		return
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO session_attendance (session_id,student_id,roll_no,status,marked_at)
 SELECT ?,p.user_id,p.roll_no,IF(t.student_id IS NULL,'ABSENT','PRESENT'),t.recorded_at`+allocationRoster+`
 LEFT JOIN attendance t ON t.allocation_id=a.id AND t.student_id=p.user_id AND t.school_date=?
 WHERE a.id=?`, id, date, in.Allocation)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusCreated, map[string]int64{"id": id}, "")
}

func (api API) SessionRoster(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	teacher := middleware.Current(r).UserID
	w.Header().Set("Cache-Control", "private, no-store")
	api.list(w, r, `SELECT m.student_id,u.full_name,m.roll_no,m.status,m.marked_at,IF(t.closed_at IS NULL,f.descriptor,NULL) AS descriptor
 FROM session_attendance m JOIN attendance_sessions t ON t.id=m.session_id JOIN teacher_allocations a ON a.id=t.allocation_id
 JOIN users u ON u.id=m.student_id LEFT JOIN face_profiles f ON f.student_id=m.student_id
 WHERE t.id=? AND a.teacher_id=? ORDER BY m.roll_no,u.full_name`, id, teacher)
}

func (api API) CloseSession(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `UPDATE attendance_sessions t JOIN teacher_allocations a ON a.id=t.allocation_id
 SET t.closed_at=COALESCE(t.closed_at,CURRENT_TIMESTAMP) WHERE t.id=? AND a.teacher_id=?`, id, middleware.Current(r).UserID)
	mutation(w, result, err, http.MethodPut)
}

func (api API) MarkSession(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	var in struct {
		Student uint64 `json:"student_id"`
		Status  string `json:"status"`
		Reason  string `json:"reason"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Student == 0 || (in.Status != models.Present && in.Status != models.Late && in.Status != models.Absent) ||
		(in.Reason != "" && !validText(in.Reason, 500)) {
		badRequest(w, "Provide a student, status and valid reason")
		return
	}
	teacher := middleware.Current(r).UserID
	ctx := r.Context()
	tx, err := api.DB.BeginTx(ctx, nil)
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	var closed bool
	err = tx.QueryRowContext(ctx, `SELECT t.closed_at IS NOT NULL FROM attendance_sessions t
 JOIN teacher_allocations a ON a.id=t.allocation_id WHERE t.id=? AND a.teacher_id=? FOR UPDATE`, id, teacher).Scan(&closed)
	if errors.Is(err, sql.ErrNoRows) {
		forbidden(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	var old string
	err = tx.QueryRowContext(ctx, "SELECT status FROM session_attendance WHERE session_id=? AND student_id=? FOR UPDATE", id, in.Student).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		forbidden(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if in.Reason == "" && (closed || in.Status == models.Absent || (old != models.Absent && old != in.Status)) {
		badRequest(w, "Enter a reason for this correction")
		return
	}
	if old != in.Status {
		_, err = tx.ExecContext(ctx, "UPDATE session_attendance SET status=?,marked_at=CURRENT_TIMESTAMP WHERE session_id=? AND student_id=?", in.Status, id, in.Student)
		if err != nil {
			databaseError(w, err)
			return
		}
		if in.Reason != "" {
			_, err = tx.ExecContext(ctx, `INSERT INTO attendance_corrections (session_id,student_id,corrected_by,old_status,new_status,reason)
    VALUES (?,?,?,?,?,?)`, id, in.Student, teacher, old, in.Status, in.Reason)
			if err != nil {
				databaseError(w, err)
				return
			}
		}
	}
	if err = tx.Commit(); err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusOK, map[string]string{"status": in.Status}, "")
}

func (api API) AttendanceCorrections(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	api.list(w, r, `SELECT l.old_status,l.new_status,l.reason,l.created_at,u.full_name
 FROM attendance_corrections l JOIN attendance_sessions t ON t.id=l.session_id
 JOIN teacher_allocations a ON a.id=t.allocation_id JOIN users u ON u.id=l.student_id
 WHERE t.id=? AND a.teacher_id=? ORDER BY l.id DESC`, id, middleware.Current(r).UserID)
}
