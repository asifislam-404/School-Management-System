package main

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
)

// Student portal login, attendance visibility, and examination results.
// Every student logs in with their roll number (e.g. 090201).
// Until they change it, the password is the roll number too.

const studentCookie = "tkni_student"

func studentLogin(w http.ResponseWriter, r *http.Request) {
	var form struct{ Roll, Password string }
	if readJSON(r, &form) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	form.Roll = normalizeRoll(form.Roll)

	var id int
	var name, saved string
	err := db.QueryRow(`SELECT s.id, s.name, s.password FROM students s
		LEFT JOIN academic_sessions ses ON ses.id = s.academic_session_id
		WHERE s.roll = ?
		ORDER BY COALESCE(ses.is_active, 0) DESC, s.id DESC LIMIT 1`, form.Roll).Scan(&id, &name, &saved)
	if err != nil || !studentPasswordOK(form.Roll, form.Password, saved) {
		sendError(w, 401, "Wrong roll number or password")
		return
	}

	tokenBytes := make([]byte, 32)
	rand.Read(tokenBytes)
	token := hex.EncodeToString(tokenBytes)
	db.Exec("INSERT INTO student_sessions (token, student_id) VALUES (?, ?)", token, id)
	http.SetCookie(w, &http.Cookie{
		Name: studentCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 8 * 60 * 60,
	})
	sendJSON(w, 200, map[string]string{"roll": form.Roll, "name": name, "role": "student"})
}

// an empty saved password means the student never changed it, so the roll number works
func studentPasswordOK(roll, password, saved string) bool {
	if saved == "" {
		return normalizeRoll(password) == roll
	}
	return checkPassword(password, saved)
}

// normalizeRoll removes spaces and puts back a missing first zero,
// so "90201" or " 090201 " both become "090201".
func normalizeRoll(roll string) string {
	roll = strings.TrimSpace(roll)
	if len(roll) == 5 && strings.Trim(roll, "0123456789") == "" {
		roll = "0" + roll
	}
	return roll
}

func studentLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(studentCookie); err == nil {
		db.Exec("DELETE FROM student_sessions WHERE token = ?", c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: studentCookie, Value: "", Path: "/", MaxAge: -1})
	sendJSON(w, 200, map[string]bool{"ok": true})
}

// loggedInStudent finds the student who owns the session cookie.
func loggedInStudent(r *http.Request) (Student, bool) {
	c, err := r.Cookie(studentCookie)
	if err != nil {
		return Student{}, false
	}
	s, err := scanStudent(db.QueryRow(`SELECT `+studentColumns+` FROM students s `+studentJoins+` WHERE s.id = (
		SELECT student_id FROM student_sessions WHERE token = ? AND created_at > datetime('now', '-8 hours'))`, c.Value))
	return s, err == nil
}

// studentMe gives the logged-in student their own profile, marksheets, and attendance summary.
func studentMe(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	results, err := examResults(s.ID, s.Class)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	if len(results) > 0 {
		s.GPA, s.Grade = results[0].GPA, results[0].Grade
	}
	var saved string
	db.QueryRow("SELECT password FROM students WHERE id = ?", s.ID).Scan(&saved)

	attRecords, attSummary := queryStudentAttendance(s.ID, s.AcademicSessionID, 0, "", "")
	examMarks := queryStudentExaminationMarks(s.ID, 0)

	sendJSON(w, 200, map[string]any{
		"student":            s,
		"results":            results,
		"examination_marks":  examMarks,
		"attendance_summary": attSummary,
		"recent_attendance":  attRecords,
		"default_password":   saved == "",
	})
}

type StudentAttendanceSummary struct {
	TotalClasses         int     `json:"total_classes"`
	TotalPresent         int     `json:"total_present"`
	TotalAbsent          int     `json:"total_absent"`
	TotalLate            int     `json:"total_late"`
	TotalLeave           int     `json:"total_leave"`
	AttendancePercentage float64 `json:"attendance_percentage"`
}

func queryStudentAttendance(studentID, sessionID, subjectID int, from, to string) ([]AttendanceRecordDTO, StudentAttendanceSummary) {
	where := []string{"a.student_id = ?"}
	args := []any{studentID}
	if sessionID > 0 {
		where = append(where, "a.academic_session_id = ?")
		args = append(args, sessionID)
	}
	if subjectID > 0 {
		where = append(where, "a.subject_id = ?")
		args = append(args, subjectID)
	}
	if from != "" {
		where = append(where, "a.attendance_date >= ?")
		args = append(args, from)
	}
	if to != "" {
		where = append(where, "a.attendance_date <= ?")
		args = append(args, to)
	}

	rows, err := db.Query(`SELECT a.id, a.student_id, s.roll, s.name, s.class_roll,
		a.class_id, c.name, a.section_id, sec.name,
		COALESCE(a.teacher_id, 0), COALESCE(t.name, CASE WHEN a.taken_by_admin = 1 THEN 'Admin' ELSE '-' END),
		COALESCE(a.subject_id, 0), COALESCE(sub.name, ''),
		a.academic_session_id, ses.name, COALESCE(a.attendance_session_id, 0),
		a.attendance_date, a.status, COALESCE(NULLIF(a.verification_method, ''), CASE WHEN a.taken_by_admin = 1 THEN 'MANUAL_ADMIN' ELSE 'MANUAL' END),
		COALESCE(NULLIF(a.verified_at, ''), a.created_at), COALESCE(a.modified_by, 0), a.remarks
		FROM attendance a
		JOIN students s ON s.id = a.student_id
		JOIN classes c ON c.id = a.class_id
		JOIN sections sec ON sec.id = a.section_id
		JOIN academic_sessions ses ON ses.id = a.academic_session_id
		LEFT JOIN teachers t ON t.id = a.teacher_id
		LEFT JOIN subjects sub ON sub.id = a.subject_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY a.attendance_date DESC, a.id DESC`, args...)
	if err != nil {
		return []AttendanceRecordDTO{}, StudentAttendanceSummary{}
	}
	defer rows.Close()

	list := []AttendanceRecordDTO{}
	var sum StudentAttendanceSummary
	for rows.Next() {
		var rec AttendanceRecordDTO
		rows.Scan(&rec.ID, &rec.StudentID, &rec.StudentRoll, &rec.StudentName, &rec.ClassRoll,
			&rec.ClassID, &rec.ClassName, &rec.SectionID, &rec.SectionName,
			&rec.TeacherID, &rec.TeacherName, &rec.SubjectID, &rec.SubjectName,
			&rec.AcademicSessionID, &rec.SessionName, &rec.AttendanceSessionID,
			&rec.AttendanceDate, &rec.Status, &rec.VerificationMethod,
			&rec.AttendanceTime, &rec.ModifiedBy, &rec.Remarks)
		list = append(list, rec)
		sum.TotalClasses++
		switch rec.Status {
		case "Present":
			sum.TotalPresent++
		case "Absent":
			sum.TotalAbsent++
		case "Late":
			sum.TotalLate++
		case "Leave":
			sum.TotalLeave++
		}
	}
	if sum.TotalClasses > 0 {
		sum.AttendancePercentage = round2(float64(sum.TotalPresent) * 100 / float64(sum.TotalClasses))
	}
	return list, sum
}

func studentAttendance(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	expireOverdueAttendanceSessions()
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	subID, _ := strconv.Atoi(r.URL.Query().Get("subject_id"))
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))

	records, summary := queryStudentAttendance(s.ID, sesID, subID, from, to)
	sendJSON(w, 200, map[string]any{
		"student_id": s.ID,
		"class_id":   s.ClassID,
		"section_id": s.SectionID,
		"summary":    summary,
		"records":    records,
	})
}

func queryStudentExaminationMarks(studentID, sessionID int) []ExaminationMarkDTO {
	where := []string{"em.student_id = ?"}
	args := []any{studentID}
	if sessionID > 0 {
		where = append(where, "em.academic_session_id = ?")
		args = append(args, sessionID)
	}
	rows, err := db.Query(`SELECT em.id, em.examination_id, e.name, e.exam_type,
		em.student_id, s.roll, s.name, em.class_id, c.name, em.section_id, sec.name,
		em.subject_id, sub.name, COALESCE(em.teacher_id, 0), COALESCE(t.name, '-'),
		em.academic_session_id, ses.name, em.obtained_marks, em.max_marks, em.percentage, em.grade, em.grade_point, em.remarks, em.updated_at
		FROM examination_marks em
		JOIN examinations e ON e.id = em.examination_id
		JOIN students s ON s.id = em.student_id
		JOIN classes c ON c.id = em.class_id
		JOIN sections sec ON sec.id = em.section_id
		JOIN subjects sub ON sub.id = em.subject_id
		JOIN academic_sessions ses ON ses.id = em.academic_session_id
		LEFT JOIN teachers t ON t.id = em.teacher_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY e.id DESC, sub.name`, args...)
	if err != nil {
		return []ExaminationMarkDTO{}
	}
	defer rows.Close()
	list := []ExaminationMarkDTO{}
	for rows.Next() {
		var m ExaminationMarkDTO
		rows.Scan(&m.ID, &m.ExaminationID, &m.ExaminationName, &m.ExamType,
			&m.StudentID, &m.StudentRoll, &m.StudentName, &m.ClassID, &m.ClassName, &m.SectionID, &m.SectionName,
			&m.SubjectID, &m.SubjectName, &m.TeacherID, &m.TeacherName,
			&m.AcademicSessionID, &m.SessionName, &m.ObtainedMarks, &m.MaxMarks, &m.Percentage, &m.Grade, &m.GradePoint, &m.Remarks, &m.UpdatedAt)
		list = append(list, m)
	}
	return list
}

func studentResults(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	legacy, err := examResults(s.ID, s.Class)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	examMarks := queryStudentExaminationMarks(s.ID, sesID)
	sendJSON(w, 200, map[string]any{
		"results":           legacy,
		"examination_marks": examMarks,
	})
}

func changeStudentPassword(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	var form struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if readJSON(r, &form) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	var saved string
	db.QueryRow("SELECT password FROM students WHERE id = ?", s.ID).Scan(&saved)
	if !studentPasswordOK(s.Roll, form.Current, saved) {
		sendError(w, 400, "Your current password is not correct")
		return
	}
	if len(form.New) < 6 {
		sendError(w, 400, "The new password must have at least 6 characters")
		return
	}
	db.Exec("UPDATE students SET password = ? WHERE id = ?", hashPassword(form.New), s.ID)
	sendJSON(w, 200, map[string]string{"message": "Password changed"})
}
