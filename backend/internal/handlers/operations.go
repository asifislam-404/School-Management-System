package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"school/backend/internal/middleware"
	"school/backend/models"
)

func (api API) AcademicYears(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		api.list(w, r, `SELECT id,name,DATE_FORMAT(starts_on,'%Y-%m-%d') AS starts_on,
   DATE_FORMAT(ends_on,'%Y-%m-%d') AS ends_on FROM academic_years ORDER BY starts_on`)
		return
	}
	var in struct {
		Name   string `json:"name"`
		Starts string `json:"starts_on"`
		Ends   string `json:"ends_on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	starts, e1 := time.Parse(time.DateOnly, in.Starts)
	ends, e2 := time.Parse(time.DateOnly, in.Ends)
	if !validText(in.Name, 80) || e1 != nil || e2 != nil || starts.Year() < 1000 || ends.Before(starts) {
		badRequest(w, "Provide a year name and valid date range")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), "INSERT INTO academic_years (name,starts_on,ends_on) VALUES (?,?,?)", in.Name, in.Starts, in.Ends)
	mutation(w, result, err, r.Method)
}

func (api API) Promotions(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		api.list(w, r, `SELECT p.id,u.full_name,fy.name AS from_year,ty.name AS to_year,
  fc.name AS from_class,fs.name AS from_section,p.from_roll_no,tc.name AS to_class,ts.name AS to_section,p.to_roll_no
  FROM student_promotions p JOIN users u ON u.id=p.student_id
  JOIN academic_years fy ON fy.id=p.from_year_id JOIN academic_years ty ON ty.id=p.to_year_id
  JOIN classes fc ON fc.id=p.from_class_id JOIN sections fs ON fs.id=p.from_section_id
  JOIN classes tc ON tc.id=p.to_class_id JOIN sections ts ON ts.id=p.to_section_id ORDER BY p.id DESC`)
		return
	}
	var in struct {
		Student uint64 `json:"student_id"`
		From    uint64 `json:"from_year_id"`
		To      uint64 `json:"to_year_id"`
		Class   uint64 `json:"class_id"`
		Section uint64 `json:"section_id"`
		Roll    string `json:"roll_no"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Roll = strings.TrimSpace(in.Roll)
	if in.Student == 0 || in.From == 0 || in.To == 0 || in.From == in.To || in.Class == 0 || in.Section == 0 || !validText(in.Roll, 50) {
		badRequest(w, "Select a student, academic years, class, section, and roll")
		return
	}
	ctx := r.Context()
	tx, err := api.DB.BeginTx(ctx, nil)
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	var class, section uint64
	var roll string
	err = tx.QueryRowContext(ctx, "SELECT class_id,section_id,roll_no FROM student_profiles WHERE user_id=? FOR UPDATE", in.Student).Scan(&class, &section, &roll)
	if errors.Is(err, sql.ErrNoRows) {
		badRequest(w, "Student is not enrolled")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	var yearsOK bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM academic_years f JOIN academic_years t ON f.ends_on<t.starts_on
  WHERE f.id=? AND t.id=?)`, in.From, in.To).Scan(&yearsOK)
	if err != nil {
		internalError(w, err)
		return
	}
	var lastYear uint64
	err = tx.QueryRowContext(ctx, "SELECT to_year_id FROM student_promotions WHERE student_id=? ORDER BY id DESC LIMIT 1", in.Student).Scan(&lastYear)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		internalError(w, err)
		return
	}
	if !yearsOK || (lastYear != 0 && lastYear != in.From) {
		badRequest(w, "Select the student's current year and a later, non-overlapping year")
		return
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO student_promotions (student_id,from_year_id,to_year_id,from_class_id,from_section_id,from_roll_no,
  to_class_id,to_section_id,to_roll_no) VALUES (?,?,?,?,?,?,?,?,?)`, in.Student, in.From, in.To, class, section, roll, in.Class, in.Section, in.Roll)
	if err != nil {
		databaseError(w, err)
		return
	}
	_, err = tx.ExecContext(ctx, "UPDATE student_profiles SET class_id=?,section_id=?,roll_no=? WHERE user_id=?", in.Class, in.Section, in.Roll, in.Student)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internalError(w, err)
		return
	}
	mutation(w, result, nil, r.Method)
}

func (api API) GuardianLinks(w http.ResponseWriter, r *http.Request) {
	claims := middleware.Current(r)
	if r.Method == http.MethodGet {
		q := `SELECT l.guardian_id,l.student_id,g.full_name AS guardian_name,u.full_name AS student_name,
   c.name AS class_name,s.name AS section_name FROM guardian_students l JOIN users g ON g.id=l.guardian_id
   JOIN users u ON u.id=l.student_id LEFT JOIN student_profiles p ON p.user_id=u.id
   LEFT JOIN classes c ON c.id=p.class_id LEFT JOIN sections s ON s.id=p.section_id`
		if claims.Role == models.Guardian {
			api.list(w, r, q+" WHERE l.guardian_id=? ORDER BY u.full_name", claims.UserID)
		} else {
			api.list(w, r, q+" ORDER BY g.full_name,u.full_name")
		}
		return
	}
	var in struct {
		Guardian uint64 `json:"guardian_id"`
		Student  uint64 `json:"student_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if r.Method == http.MethodDelete {
		result, err := api.DB.ExecContext(r.Context(), "DELETE FROM guardian_students WHERE guardian_id=? AND student_id=?", in.Guardian, in.Student)
		mutation(w, result, err, r.Method)
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO guardian_students (guardian_id,student_id)
 SELECT g.id,u.id FROM users g JOIN users u ON u.id=? AND u.role=? WHERE g.id=? AND g.role=?`,
		in.Student, models.Student, in.Guardian, models.Guardian)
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
		badRequest(w, "Choose a guardian account and student account")
		return
	}
	middleware.Write(w, http.StatusCreated, map[string]any{}, "")
}

func (api API) GuardianView(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := optionalID(w, r.PathValue("student"))
		if !ok {
			return
		}
		var allowed bool
		err := api.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM guardian_students l JOIN users u ON u.id=l.student_id AND u.role=?
   JOIN users g ON g.id=l.guardian_id AND g.role=? WHERE l.guardian_id=? AND l.student_id=?)`,
			models.Student, models.Guardian, middleware.Current(r).UserID, id).Scan(&allowed)
		if err != nil {
			internalError(w, err)
			return
		}
		if !allowed {
			forbidden(w)
			return
		}
		next(w, middleware.ForStudentView(r, id))
	}
}

func (api API) Notifications(w http.ResponseWriter, r *http.Request) {
	id := middleware.Current(r).UserID
	now := schoolTime()
	api.list(w, r, `SELECT kind,title,event_date FROM (
 SELECT 'HOMEWORK' AS kind,h.title,DATE_FORMAT(h.due_at,'%Y-%m-%d') AS event_date
 FROM homework h JOIN teacher_allocations a ON a.id=h.allocation_id
 JOIN student_profiles p ON p.class_id=a.class_id AND p.section_id=a.section_id
 LEFT JOIN homework_submissions s ON s.homework_id=h.id AND s.student_id=p.user_id
 WHERE p.user_id=? AND s.id IS NULL AND h.due_at>=?
 UNION ALL
 SELECT 'FEE',i.title,DATE_FORMAT(i.due_date,'%Y-%m-%d') FROM fee_invoices i
 WHERE i.student_id=? AND (i.principal>i.principal_paid OR i.fine>i.fine_paid)
 UNION ALL
 SELECT 'RESULT',CONCAT(m.term,' · ',b.name),NULL FROM report_marks m
 JOIN teacher_allocations a ON a.id=m.allocation_id JOIN subjects b ON b.id=a.subject_id WHERE m.student_id=?
 ) items ORDER BY event_date IS NULL,event_date,title`, id, now.Format(time.DateTime), id, id)
}

func (api API) AdminReport(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		values := r.URL.Query()
		start, end := values.Get("from"), values.Get("to")
		begin, e1 := time.Parse(time.DateOnly, start)
		finish, e2 := time.Parse(time.DateOnly, end)
		if e1 != nil || e2 != nil || finish.Before(begin) || finish.Sub(begin) > 366*24*time.Hour {
			badRequest(w, "Choose a date range of up to one year")
			return
		}
		class, ok := optionalID(w, values.Get("class_id"))
		if !ok {
			return
		}
		if kind == "cash" {
			api.list(w, r, `SELECT DATE_FORMAT(TIMESTAMPADD(SECOND,UNIX_TIMESTAMP(r.created_at)+21600,'1970-01-01 00:00:00'),'%Y-%m-%d') AS received_on,
   COUNT(*) AS receipt_count,SUM(r.amount) AS total_poisha FROM cash_receipts r
   JOIN fee_invoices i ON i.id=r.invoice_id LEFT JOIN student_profiles p ON p.user_id=i.student_id
   WHERE UNIX_TIMESTAMP(r.created_at)>=? AND UNIX_TIMESTAMP(r.created_at)<?
    AND (?=0 OR COALESCE((SELECT m.from_class_id FROM student_promotions m
      WHERE m.student_id=i.student_id AND m.promoted_at>r.created_at ORDER BY m.id LIMIT 1),p.class_id)=?)
   GROUP BY DATE_FORMAT(TIMESTAMPADD(SECOND,UNIX_TIMESTAMP(r.created_at)+21600,'1970-01-01 00:00:00'),'%Y-%m-%d') ORDER BY received_on`, begin.Unix()-21600, finish.AddDate(0, 0, 1).Unix()-21600, class, class)
			return
		}
		api.list(w, r, `SELECT DATE_FORMAT(t.school_date,'%Y-%m-%d') AS school_date,c.name AS class_name,s.name AS section_name,
   b.name AS subject,u.full_name,m.roll_no,m.status FROM session_attendance m JOIN attendance_sessions t ON t.id=m.session_id
   JOIN teacher_allocations a ON a.id=t.allocation_id JOIN classes c ON c.id=a.class_id
   JOIN sections s ON s.id=a.section_id JOIN subjects b ON b.id=a.subject_id JOIN users u ON u.id=m.student_id
   WHERE t.closed_at IS NOT NULL AND t.school_date BETWEEN ? AND ? AND (?=0 OR c.id=?)
   ORDER BY t.school_date,c.name,s.name,b.name,m.roll_no`, start, end, class, class)
	}
}
