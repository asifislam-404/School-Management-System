package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"school/backend/internal/middleware"
	"school/backend/models"
)

func (api API) StudentAttendance(w http.ResponseWriter, r *http.Request) {
	id := middleware.Current(r).UserID
	api.list(w, r, `SELECT DATE_FORMAT(t.school_date,'%Y-%m-%d') AS school_date, b.name AS subject,
 c.name AS class_name,s.name AS section_name,u.full_name AS teacher,m.status,1 AS completed_session
 FROM session_attendance m JOIN attendance_sessions t ON t.id=m.session_id
 JOIN teacher_allocations a ON a.id=t.allocation_id JOIN subjects b ON b.id=a.subject_id
 JOIN classes c ON c.id=a.class_id JOIN sections s ON s.id=a.section_id JOIN users u ON u.id=a.teacher_id
 WHERE m.student_id=? AND t.closed_at IS NOT NULL
 UNION ALL
 SELECT DATE_FORMAT(t.school_date,'%Y-%m-%d'), b.name,c.name,s.name,u.full_name,'PRESENT',0
 FROM attendance t JOIN teacher_allocations a ON a.id=t.allocation_id JOIN subjects b ON b.id=a.subject_id
 JOIN classes c ON c.id=a.class_id JOIN sections s ON s.id=a.section_id JOIN users u ON u.id=a.teacher_id
 WHERE t.student_id=? AND NOT EXISTS (
  SELECT 1 FROM attendance_sessions x JOIN session_attendance m ON m.session_id=x.id
  WHERE x.allocation_id=t.allocation_id AND x.school_date=t.school_date AND x.closed_at IS NOT NULL AND m.student_id=t.student_id
 )
 ORDER BY school_date DESC,subject`, id, id)
}

func (api API) StudentProfile(w http.ResponseWriter, r *http.Request) {
	var name, email, registrationNumber string
	var class, section, roll sql.NullString
	err := api.DB.QueryRowContext(r.Context(), `SELECT u.full_name,COALESCE(u.email,''),COALESCE(u.registration_number,''),c.name,s.name,p.roll_no FROM users u
 LEFT JOIN student_profiles p ON p.user_id=u.id LEFT JOIN classes c ON c.id=p.class_id
 LEFT JOIN sections s ON s.id=p.section_id WHERE u.id=? AND u.role=?`, middleware.Current(r).UserID, models.Student).
		Scan(&name, &email, &registrationNumber, &class, &section, &roll)
	if errors.Is(err, sql.ErrNoRows) {
		forbidden(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	middleware.Write(w, http.StatusOK, map[string]string{"full_name": name, "email": email, "registration_number": registrationNumber,
		"class_name": class.String, "section_name": section.String, "roll_no": roll.String}, "")
}

func (api API) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if len(input.Current) > 72 || len(input.New) < 8 || len(input.New) > 72 || input.Current == input.New {
		badRequest(w, "Choose a different password of 8?72 bytes")
		return
	}
	id := middleware.Current(r).UserID
	ctx := r.Context()
	var old string
	err := api.DB.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=? AND role=?", id, models.Student).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		forbidden(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(old), []byte(input.Current)) != nil {
		badRequest(w, "Current password is incorrect")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.New), bcrypt.DefaultCost)
	if err != nil {
		internalError(w, err)
		return
	}
	result, err := api.DB.ExecContext(ctx, "UPDATE users SET password_hash=? WHERE id=? AND password_hash=?", hash, id, old)
	mutation(w, result, err, http.MethodPut)
}

func (api API) Routine(w http.ResponseWriter, r *http.Request) {
	claims := middleware.Current(r)
	if r.Method == http.MethodGet {
		q := `SELECT t.id,t.weekday,TIME_FORMAT(t.starts_at,'%H:%i') AS starts_at,TIME_FORMAT(t.ends_at,'%H:%i') AS ends_at,
  b.name AS subject,c.name AS class_name,s.name AS section_name,u.full_name AS teacher
  FROM class_routine t JOIN teacher_allocations a ON a.id=t.allocation_id JOIN subjects b ON b.id=a.subject_id
  JOIN classes c ON c.id=a.class_id JOIN sections s ON s.id=a.section_id JOIN users u ON u.id=a.teacher_id`
		var args []any
		if claims.Role == models.Student {
			q += " JOIN student_profiles p ON p.class_id=a.class_id AND p.section_id=a.section_id WHERE p.user_id=?"
			args = append(args, claims.UserID)
		}
		api.list(w, r, q+" ORDER BY t.weekday,t.starts_at", args...)
		return
	}
	if r.Method == http.MethodDelete {
		api.deletePortalRecord(w, r, "DELETE FROM class_routine WHERE id=?")
		return
	}
	var in struct {
		Allocation uint64 `json:"allocation_id"`
		Weekday    *int   `json:"weekday"`
		Start      string `json:"starts_at"`
		End        string `json:"ends_at"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	start, e1 := time.Parse("15:04", in.Start)
	end, e2 := time.Parse("15:04", in.End)
	if in.Allocation == 0 || in.Weekday == nil || *in.Weekday < 0 || *in.Weekday > 6 || e1 != nil || e2 != nil || !end.After(start) {
		badRequest(w, "Choose an allocation, day, and valid time range")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), "INSERT INTO class_routine (allocation_id,weekday,starts_at,ends_at) VALUES (?,?,?,?)", in.Allocation, *in.Weekday, in.Start+":00", in.End+":00")
	mutation(w, result, err, r.Method)
}

func (api API) deletePortalRecord(w http.ResponseWriter, r *http.Request, query string) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	result, err := api.DB.ExecContext(r.Context(), query, id)
	mutation(w, result, err, r.Method)
}

func (api API) Notices(w http.ResponseWriter, r *http.Request) {
	claims := middleware.Current(r)
	if r.Method == http.MethodGet {
		q := `SELECT n.id,n.title,n.message,n.created_at,c.name AS class_name,s.name AS section_name
  FROM school_notices n JOIN classes c ON c.id=n.class_id LEFT JOIN sections s ON s.id=n.section_id`
		var args []any
		if claims.Role == models.Student {
			q += " JOIN student_profiles p ON p.class_id=n.class_id AND (n.section_id IS NULL OR n.section_id=p.section_id) WHERE p.user_id=?"
			args = append(args, claims.UserID)
		}
		api.list(w, r, q+" ORDER BY n.id DESC", args...)
		return
	}
	if r.Method == http.MethodDelete {
		api.deletePortalRecord(w, r, "DELETE FROM school_notices WHERE id=?")
		return
	}
	var in struct {
		Class   uint64  `json:"class_id"`
		Section *uint64 `json:"section_id"`
		Title   string  `json:"title"`
		Message string  `json:"message"`
	}
	if !readJSONLimit(w, r, &in, 32768) {
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Message = strings.TrimSpace(in.Message)
	if in.Class == 0 || !validText(in.Title, 150) || !validText(in.Message, 4000) {
		badRequest(w, "Provide a class, title, and notice")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), "INSERT INTO school_notices (class_id,section_id,title,message) VALUES (?,?,?,?)", in.Class, in.Section, in.Title, in.Message)
	mutation(w, result, err, r.Method)
}
