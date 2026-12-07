package main

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// ===================== Academic Sessions =====================

type AcademicSession struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	IsActive  bool   `json:"is_active"`
	CreatedAt string `json:"created_at"`
}

func listSessions(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, name, start_date, end_date, is_active, created_at FROM academic_sessions ORDER BY is_active DESC, id DESC")
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []AcademicSession{}
	for rows.Next() {
		var s AcademicSession
		var active int
		rows.Scan(&s.ID, &s.Name, &s.StartDate, &s.EndDate, &active, &s.CreatedAt)
		s.IsActive = active == 1
		list = append(list, s)
	}
	sendJSON(w, 200, list)
}

func adminAddSession(w http.ResponseWriter, r *http.Request) {
	var f struct {
		Name      string `json:"name"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
		IsActive  bool   `json:"is_active"`
	}
	if readJSON(r, &f) != nil || strings.TrimSpace(f.Name) == "" {
		sendError(w, 400, "Session name is required (e.g. 2026-2027)")
		return
	}
	f.Name = strings.TrimSpace(f.Name)

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	if f.IsActive {
		tx.Exec("UPDATE academic_sessions SET is_active = 0")
	}
	activeInt := 0
	if f.IsActive {
		activeInt = 1
	}
	res, err := tx.Exec("INSERT INTO academic_sessions (name, start_date, end_date, is_active) VALUES (?, ?, ?, ?)",
		f.Name, strings.TrimSpace(f.StartDate), strings.TrimSpace(f.EndDate), activeInt)
	if err != nil {
		sendError(w, 409, "Academic session already exists")
		return
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 201, AcademicSession{ID: int(id), Name: f.Name, StartDate: f.StartDate, EndDate: f.EndDate, IsActive: f.IsActive})
}

func adminUpdateSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid session ID")
		return
	}
	var f struct {
		Name      string `json:"name"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
		IsActive  bool   `json:"is_active"`
	}
	if readJSON(r, &f) != nil || strings.TrimSpace(f.Name) == "" {
		sendError(w, 400, "Session name is required")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	if f.IsActive {
		tx.Exec("UPDATE academic_sessions SET is_active = 0")
	}
	activeInt := 0
	if f.IsActive {
		activeInt = 1
	}
	res, err := tx.Exec("UPDATE academic_sessions SET name=?, start_date=?, end_date=?, is_active=? WHERE id=?",
		strings.TrimSpace(f.Name), strings.TrimSpace(f.StartDate), strings.TrimSpace(f.EndDate), activeInt, id)
	if err != nil {
		sendError(w, 409, "Session name already exists")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Session not found")
		return
	}
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func adminDeleteSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid session ID")
		return
	}
	var active int
	if err := db.QueryRow("SELECT is_active FROM academic_sessions WHERE id = ?", id).Scan(&active); err != nil {
		sendError(w, 404, "Session not found")
		return
	}
	if active == 1 {
		sendError(w, 400, "Cannot delete the active academic session")
		return
	}
	var refs int
	db.QueryRow("SELECT COUNT(*) FROM student_class_assignments WHERE academic_session_id = ?", id).Scan(&refs)
	if refs > 0 {
		sendError(w, 409, "Cannot delete a session that has enrolled students")
		return
	}
	db.Exec("DELETE FROM academic_sessions WHERE id = ?", id)
	sendJSON(w, 200, map[string]bool{"ok": true})
}

// ===================== Teacher Account Management (Admin) =====================

type AdminTeacherView struct {
	ID              int    `json:"id"`
	TeacherCode     string `json:"teacher_code"`
	Name            string `json:"name"`
	Designation     string `json:"designation"`
	Subject         string `json:"subject"`
	Qualification   string `json:"qualification"`
	Email           string `json:"email"`
	Phone           string `json:"phone"`
	IsActive        bool   `json:"is_active"`
	AssignmentCount int    `json:"assignment_count"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

func nextTeacherCode(tx *sql.Tx) string {
	var maxID int
	tx.QueryRow("SELECT COALESCE(MAX(id), 0) FROM teachers").Scan(&maxID)
	for seq := maxID + 1; ; seq++ {
		code := fmt.Sprintf("TCH-%04d", seq)
		var exists int
		if tx.QueryRow("SELECT COUNT(*) FROM teachers WHERE teacher_code = ?", code).Scan(&exists) == nil && exists == 0 {
			return code
		}
	}
}

func adminListTeachers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`SELECT t.id, COALESCE(t.teacher_code, ''), t.name, t.designation, t.subject,
		t.qualification, t.email, COALESCE(t.phone, ''), t.is_active,
		(SELECT COUNT(*) FROM teacher_subject_assignments tsa WHERE tsa.teacher_id = t.id),
		COALESCE(t.created_at, ''), COALESCE(t.updated_at, '')
		FROM teachers t ORDER BY t.id DESC`)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []AdminTeacherView{}
	for rows.Next() {
		var t AdminTeacherView
		var active int
		rows.Scan(&t.ID, &t.TeacherCode, &t.Name, &t.Designation, &t.Subject, &t.Qualification,
			&t.Email, &t.Phone, &active, &t.AssignmentCount, &t.CreatedAt, &t.UpdatedAt)
		t.IsActive = active == 1
		list = append(list, t)
	}
	sendJSON(w, 200, list)
}

func adminAddTeacher(w http.ResponseWriter, r *http.Request) {
	var f struct {
		Name          string `json:"name"`
		Designation   string `json:"designation"`
		Subject       string `json:"subject"`
		Qualification string `json:"qualification"`
		Email         string `json:"email"`
		Phone         string `json:"phone"`
		Password      string `json:"password"`
		IsActive      *bool  `json:"is_active"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	f.Name = strings.TrimSpace(f.Name)
	f.Designation = strings.TrimSpace(f.Designation)
	f.Subject = strings.TrimSpace(f.Subject)
	f.Qualification = strings.TrimSpace(f.Qualification)
	f.Email = strings.TrimSpace(f.Email)
	f.Phone = strings.TrimSpace(f.Phone)
	if f.Name == "" || f.Designation == "" || f.Subject == "" {
		sendError(w, 400, "Name, designation and primary subject are required")
		return
	}
	if len(f.Password) < 6 {
		sendError(w, 400, "Initial password must be at least 6 characters")
		return
	}
	if f.Email != "" {
		var dup int
		db.QueryRow("SELECT COUNT(*) FROM teachers WHERE LOWER(email) = LOWER(?)", f.Email).Scan(&dup)
		if dup > 0 {
			sendError(w, 409, "A teacher with this email already exists")
			return
		}
	}

	hash, err := hashBcrypt(f.Password)
	if err != nil {
		sendError(w, 500, "Password hashing failed")
		return
	}

	isActive := 1
	if f.IsActive != nil && !*f.IsActive {
		isActive = 0
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	code := nextTeacherCode(tx)
	res, err := tx.Exec(`INSERT INTO teachers (teacher_code, name, designation, subject, qualification, email, phone, password_hash, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`,
		code, f.Name, f.Designation, f.Subject, f.Qualification, f.Email, f.Phone, hash, isActive)
	if err != nil {
		sendError(w, 500, "Failed to create teacher")
		return
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 201, AdminTeacherView{
		ID: int(id), TeacherCode: code, Name: f.Name, Designation: f.Designation,
		Subject: f.Subject, Qualification: f.Qualification, Email: f.Email, Phone: f.Phone,
		IsActive: isActive == 1,
	})
}

func adminUpdateTeacher(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid teacher ID")
		return
	}
	var f struct {
		Name          string `json:"name"`
		Designation   string `json:"designation"`
		Subject       string `json:"subject"`
		Qualification string `json:"qualification"`
		Email         string `json:"email"`
		Phone         string `json:"phone"`
		IsActive      *bool  `json:"is_active"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	f.Name = strings.TrimSpace(f.Name)
	f.Designation = strings.TrimSpace(f.Designation)
	f.Subject = strings.TrimSpace(f.Subject)
	f.Qualification = strings.TrimSpace(f.Qualification)
	f.Email = strings.TrimSpace(f.Email)
	f.Phone = strings.TrimSpace(f.Phone)
	if f.Name == "" || f.Designation == "" || f.Subject == "" {
		sendError(w, 400, "Name, designation and primary subject are required")
		return
	}
	if f.Email != "" {
		var dup int
		db.QueryRow("SELECT COUNT(*) FROM teachers WHERE LOWER(email) = LOWER(?) AND id != ?", f.Email, id).Scan(&dup)
		if dup > 0 {
			sendError(w, 409, "Another teacher already uses this email")
			return
		}
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	var currentActive int
	if err := tx.QueryRow("SELECT is_active FROM teachers WHERE id = ?", id).Scan(&currentActive); err != nil {
		sendError(w, 404, "Teacher not found")
		return
	}
	newActive := currentActive
	if f.IsActive != nil {
		if *f.IsActive {
			newActive = 1
		} else {
			newActive = 0
		}
	}

	_, err = tx.Exec(`UPDATE teachers SET name=?, designation=?, subject=?, qualification=?, email=?, phone=?, is_active=?, updated_at=datetime('now') WHERE id=?`,
		f.Name, f.Designation, f.Subject, f.Qualification, f.Email, f.Phone, newActive, id)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	if newActive == 0 {
		tx.Exec("DELETE FROM teacher_sessions WHERE teacher_id = ?", id)
	}
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func adminToggleTeacherStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid teacher ID")
		return
	}
	var f struct {
		IsActive bool `json:"is_active"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	active := 0
	if f.IsActive {
		active = 1
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE teachers SET is_active = ?, updated_at = datetime('now') WHERE id = ?", active, id)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Teacher not found")
		return
	}
	if active == 0 {
		tx.Exec("DELETE FROM teacher_sessions WHERE teacher_id = ?", id)
	}
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "is_active": f.IsActive})
}

func adminResetTeacherPassword(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid teacher ID")
		return
	}
	var f struct {
		Password string `json:"password"`
	}
	if readJSON(r, &f) != nil || len(f.Password) < 6 {
		sendError(w, 400, "New password must be at least 6 characters")
		return
	}
	hash, err := hashBcrypt(f.Password)
	if err != nil {
		sendError(w, 500, "Password hashing failed")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE teachers SET password_hash = ?, updated_at = datetime('now') WHERE id = ?", hash, id)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Teacher not found")
		return
	}
	tx.Exec("DELETE FROM teacher_sessions WHERE teacher_id = ?", id)
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]string{"message": "Teacher password reset successfully"})
}

func adminDeleteTeacher(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid teacher ID")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	// Preserve historical attendance & examination marks while clearing teacher reference
	tx.Exec("UPDATE attendance SET teacher_id = NULL WHERE teacher_id = ?", id)
	tx.Exec("UPDATE examination_marks SET teacher_id = NULL WHERE teacher_id = ?", id)
	tx.Exec("DELETE FROM teacher_sessions WHERE teacher_id = ?", id)
	tx.Exec("DELETE FROM teacher_subject_assignments WHERE teacher_id = ?", id)
	tx.Exec("DELETE FROM teacher_class_assignments WHERE teacher_id = ?", id)
	res, err := tx.Exec("DELETE FROM teachers WHERE id = ?", id)
	if err != nil {
		sendError(w, 500, "Failed to delete teacher")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Teacher not found")
		return
	}
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

// ===================== Class and Section Management (Admin) =====================

type SectionDTO struct {
	ID           int    `json:"id"`
	ClassID      int    `json:"class_id"`
	ClassName    string `json:"class_name,omitempty"`
	ClassCode    int    `json:"class_code,omitempty"`
	Code         int    `json:"code"`
	Name         string `json:"name"`
	StudentCount int    `json:"student_count"`
}

type ClassDTO struct {
	ID           int          `json:"id"`
	Code         int          `json:"code"`
	Name         string       `json:"name"`
	StudentCount int          `json:"student_count"`
	Sections     []SectionDTO `json:"sections"`
}

func adminListClasses(w http.ResponseWriter, r *http.Request) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}

	cRows, err := db.Query("SELECT id, code, name FROM classes ORDER BY code")
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	var list []ClassDTO
	byID := map[int]int{}
	for cRows.Next() {
		var c ClassDTO
		cRows.Scan(&c.ID, &c.Code, &c.Name)
		c.Sections = []SectionDTO{}
		byID[c.ID] = len(list)
		list = append(list, c)
	}
	cRows.Close()

	sRows, err := db.Query(`SELECT sec.id, sec.class_id, sec.code, sec.name,
		(SELECT COUNT(*) FROM student_class_assignments sca WHERE sca.section_id = sec.id AND sca.academic_session_id = ?)
		FROM sections sec ORDER BY sec.class_id, sec.code`, sesID)
	if err == nil {
		for sRows.Next() {
			var s SectionDTO
			sRows.Scan(&s.ID, &s.ClassID, &s.Code, &s.Name, &s.StudentCount)
			if idx, ok := byID[s.ClassID]; ok {
				list[idx].Sections = append(list[idx].Sections, s)
				list[idx].StudentCount += s.StudentCount
			}
		}
		sRows.Close()
	}
	sendJSON(w, 200, list)
}

func adminAddClass(w http.ResponseWriter, r *http.Request) {
	var f struct {
		Code     int      `json:"code"`
		Name     string   `json:"name"`
		Sections []string `json:"sections"`
	}
	if readJSON(r, &f) != nil || f.Code < 1 || f.Code > 99 {
		sendError(w, 400, "Class number (1-99) is required")
		return
	}
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" {
		f.Name = fmt.Sprintf("Class %d", f.Code)
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec("INSERT INTO classes (code, name) VALUES (?, ?)", f.Code, f.Name)
	if err != nil {
		sendError(w, 409, "Class code or name already exists")
		return
	}
	cid, _ := res.LastInsertId()

	if len(f.Sections) == 0 {
		f.Sections = []string{"Section A", "Section B"}
	}
	for i, secName := range f.Sections {
		secName = strings.TrimSpace(secName)
		if secName == "" {
			continue
		}
		tx.Exec("INSERT INTO sections (class_id, code, name) VALUES (?, ?, ?)", cid, i+1, secName)
	}
	// Link default subjects for the new class code
	for _, subName := range defaultSubjectsFor(f.Code) {
		var subID int
		if tx.QueryRow("SELECT id FROM subjects WHERE name = ?", subName).Scan(&subID) == nil {
			tx.Exec("INSERT OR IGNORE INTO class_subjects (class_id, subject_id) VALUES (?, ?)", cid, subID)
		}
	}

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 201, map[string]any{"id": cid, "code": f.Code, "name": f.Name})
}

func adminUpdateClass(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid class ID")
		return
	}
	var f struct {
		Name string `json:"name"`
	}
	if readJSON(r, &f) != nil || strings.TrimSpace(f.Name) == "" {
		sendError(w, 400, "Class name is required")
		return
	}
	res, err := db.Exec("UPDATE classes SET name = ?, updated_at = datetime('now') WHERE id = ?", strings.TrimSpace(f.Name), id)
	if err != nil {
		sendError(w, 409, "Class name already exists")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Class not found")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func adminDeleteClass(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid class ID")
		return
	}
	var stuCount int
	db.QueryRow("SELECT COUNT(*) FROM student_class_assignments WHERE class_id = ?", id).Scan(&stuCount)
	if stuCount > 0 {
		sendError(w, 409, "Cannot delete a class with enrolled students")
		return
	}
	res, _ := db.Exec("DELETE FROM classes WHERE id = ?", id)
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Class not found")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func adminListSections(w http.ResponseWriter, r *http.Request) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}
	where, args := "1=1", []any{sesID}
	if cid, err := strconv.Atoi(r.URL.Query().Get("class_id")); err == nil && cid > 0 {
		where = "sec.class_id = ?"
		args = append(args, cid)
	}
	rows, err := db.Query(`SELECT sec.id, sec.class_id, c.name, c.code, sec.code, sec.name,
		(SELECT COUNT(*) FROM student_class_assignments sca WHERE sca.section_id = sec.id AND sca.academic_session_id = ?)
		FROM sections sec JOIN classes c ON c.id = sec.class_id
		WHERE `+where+` ORDER BY c.code, sec.code`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []SectionDTO{}
	for rows.Next() {
		var s SectionDTO
		rows.Scan(&s.ID, &s.ClassID, &s.ClassName, &s.ClassCode, &s.Code, &s.Name, &s.StudentCount)
		list = append(list, s)
	}
	sendJSON(w, 200, list)
}

func adminAddSection(w http.ResponseWriter, r *http.Request) {
	var f struct {
		ClassID int    `json:"class_id"`
		Name    string `json:"name"`
		Code    int    `json:"code"`
	}
	if readJSON(r, &f) != nil || f.ClassID <= 0 || strings.TrimSpace(f.Name) == "" {
		sendError(w, 400, "Class and section name are required")
		return
	}
	f.Name = strings.TrimSpace(f.Name)

	var exists int
	if db.QueryRow("SELECT 1 FROM classes WHERE id = ?", f.ClassID).Scan(&exists) != nil {
		sendError(w, 404, "Class not found")
		return
	}
	if f.Code <= 0 {
		db.QueryRow("SELECT COALESCE(MAX(code), 0) + 1 FROM sections WHERE class_id = ?", f.ClassID).Scan(&f.Code)
	}
	if f.Code < 1 || f.Code > 99 {
		sendError(w, 400, "Section code must be between 1 and 99")
		return
	}
	res, err := db.Exec("INSERT INTO sections (class_id, code, name) VALUES (?, ?, ?)", f.ClassID, f.Code, f.Name)
	if err != nil {
		sendError(w, 409, "Section name or code already exists in this class")
		return
	}
	id, _ := res.LastInsertId()
	sendJSON(w, 201, SectionDTO{ID: int(id), ClassID: f.ClassID, Code: f.Code, Name: f.Name})
}

func adminUpdateSection(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid section ID")
		return
	}
	var f struct {
		Name string `json:"name"`
	}
	if readJSON(r, &f) != nil || strings.TrimSpace(f.Name) == "" {
		sendError(w, 400, "Section name is required")
		return
	}
	res, err := db.Exec("UPDATE sections SET name = ?, updated_at = datetime('now') WHERE id = ?", strings.TrimSpace(f.Name), id)
	if err != nil {
		sendError(w, 409, "Section name already exists in this class")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Section not found")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func adminDeleteSection(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid section ID")
		return
	}
	var stuCount int
	db.QueryRow("SELECT COUNT(*) FROM student_class_assignments WHERE section_id = ?", id).Scan(&stuCount)
	if stuCount > 0 {
		sendError(w, 409, "Cannot delete a section that still has enrolled students")
		return
	}
	var attCount int
	db.QueryRow("SELECT COUNT(*) FROM attendance WHERE section_id = ?", id).Scan(&attCount)
	if attCount > 0 {
		sendError(w, 409, "Cannot delete a section with historical attendance records")
		return
	}
	res, _ := db.Exec("DELETE FROM sections WHERE id = ?", id)
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Section not found")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

// ===================== Subject Management (Admin) =====================

type SubjectDTO struct {
	ID       int   `json:"id"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	ClassIDs []int `json:"class_ids"`
}

func adminListSubjects(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, name, code FROM subjects ORDER BY id")
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	list := []SubjectDTO{}
	byID := map[int]int{}
	for rows.Next() {
		var s SubjectDTO
		rows.Scan(&s.ID, &s.Name, &s.Code)
		s.ClassIDs = []int{}
		byID[s.ID] = len(list)
		list = append(list, s)
	}
	rows.Close()

	csRows, err := db.Query("SELECT class_id, subject_id FROM class_subjects ORDER BY class_id")
	if err == nil {
		for csRows.Next() {
			var cid, sid int
			csRows.Scan(&cid, &sid)
			if idx, ok := byID[sid]; ok {
				list[idx].ClassIDs = append(list[idx].ClassIDs, cid)
			}
		}
		csRows.Close()
	}
	sendJSON(w, 200, list)
}

func adminAddSubject(w http.ResponseWriter, r *http.Request) {
	var f struct {
		Name     string `json:"name"`
		Code     string `json:"code"`
		ClassIDs []int  `json:"class_ids"`
	}
	if readJSON(r, &f) != nil || strings.TrimSpace(f.Name) == "" {
		sendError(w, 400, "Subject name is required")
		return
	}
	f.Name = strings.TrimSpace(f.Name)
	f.Code = strings.ToUpper(strings.TrimSpace(f.Code))

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec("INSERT INTO subjects (name, code) VALUES (?, ?)", f.Name, f.Code)
	if err != nil {
		sendError(w, 409, "Subject already exists")
		return
	}
	sid, _ := res.LastInsertId()
	for _, cid := range f.ClassIDs {
		tx.Exec("INSERT OR IGNORE INTO class_subjects (class_id, subject_id) VALUES (?, ?)", cid, sid)
		tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
			SELECT sca.student_id, ?, sca.class_id, sca.section_id, sca.academic_session_id
			FROM student_class_assignments sca
			WHERE sca.class_id = ?`, sid, cid)
	}
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 201, SubjectDTO{ID: int(sid), Name: f.Name, Code: f.Code, ClassIDs: f.ClassIDs})
}

func adminUpdateSubject(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid subject ID")
		return
	}
	var f struct {
		Name     string `json:"name"`
		Code     string `json:"code"`
		ClassIDs []int  `json:"class_ids"`
	}
	if readJSON(r, &f) != nil || strings.TrimSpace(f.Name) == "" {
		sendError(w, 400, "Subject name is required")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec("UPDATE subjects SET name = ?, code = ? WHERE id = ?", strings.TrimSpace(f.Name), strings.ToUpper(strings.TrimSpace(f.Code)), id)
	if err != nil {
		sendError(w, 409, "Subject name already exists")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Subject not found")
		return
	}
	if f.ClassIDs != nil {
		prevClasses := map[int]bool{}
		if pRows, err := tx.Query("SELECT class_id FROM class_subjects WHERE subject_id = ?", id); err == nil {
			for pRows.Next() {
				var pc int
				pRows.Scan(&pc)
				prevClasses[pc] = true
			}
			pRows.Close()
		}
		tx.Exec("DELETE FROM class_subjects WHERE subject_id = ?", id)
		for _, cid := range f.ClassIDs {
			tx.Exec("INSERT OR IGNORE INTO class_subjects (class_id, subject_id) VALUES (?, ?)", cid, id)
			if !prevClasses[cid] {
				tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
					SELECT sca.student_id, ?, sca.class_id, sca.section_id, sca.academic_session_id
					FROM student_class_assignments sca
					WHERE sca.class_id = ?`, id, cid)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func adminDeleteSubject(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid subject ID")
		return
	}
	var refs int
	db.QueryRow("SELECT COUNT(*) FROM teacher_subject_assignments WHERE subject_id = ?", id).Scan(&refs)
	if refs > 0 {
		sendError(w, 409, "Cannot delete a subject assigned to teachers")
		return
	}
	var markRefs int
	db.QueryRow("SELECT COUNT(*) FROM examination_marks WHERE subject_id = ?", id).Scan(&markRefs)
	if markRefs > 0 {
		sendError(w, 409, "Cannot delete a subject with examination marks")
		return
	}
	res, _ := db.Exec("DELETE FROM subjects WHERE id = ?", id)
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Subject not found")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

// ===================== Student Section Assignments & Promotion =====================

func adminAssignStudent(w http.ResponseWriter, r *http.Request) {
	var f struct {
		StudentID         int `json:"student_id"`
		ClassID           int `json:"class_id"`
		SectionID         int `json:"section_id"`
		AcademicSessionID int `json:"academic_session_id"`
		ClassRoll         int `json:"class_roll"`
	}
	if readJSON(r, &f) != nil || f.StudentID <= 0 || f.ClassID <= 0 || f.SectionID <= 0 {
		sendError(w, 400, "Student, class and section are required")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = activeSessionID()
	}

	var classCode, secCode, secClassID int
	if db.QueryRow("SELECT code FROM classes WHERE id = ?", f.ClassID).Scan(&classCode) != nil {
		sendError(w, 404, "Class not found")
		return
	}
	if db.QueryRow("SELECT class_id, code FROM sections WHERE id = ?", f.SectionID).Scan(&secClassID, &secCode) != nil || secClassID != f.ClassID {
		sendError(w, 400, "Invalid section for the selected class")
		return
	}
	studentWriteMu.Lock()
	defer studentWriteMu.Unlock()

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	if f.ClassRoll <= 0 {
		nextRoll, err := computeNextClassRoll(tx, f.AcademicSessionID, f.ClassID, f.SectionID, classCode, secCode)
		if err != nil {
			sendError(w, 409, err.Error())
			return
		}
		f.ClassRoll = nextRoll
	}
	if f.ClassRoll < 1 || f.ClassRoll > 99 {
		sendError(w, 400, "Class roll must be between 1 and 99")
		return
	}

	var prevClassID int
	_ = tx.QueryRow(`SELECT class_id FROM student_class_assignments WHERE student_id = ? AND academic_session_id = ?`,
		f.StudentID, f.AcademicSessionID).Scan(&prevClassID)

	if f.AcademicSessionID == activeSessionID() {
		tx.Exec("UPDATE student_class_assignments SET is_current = 0 WHERE student_id = ?", f.StudentID)
		newRoll := rollCode(classCode, secCode, f.ClassRoll)
		if _, err := tx.Exec(`UPDATE students SET roll=?, class=?, section=?, class_roll=?, class_id=?, section_id=?, academic_session_id=? WHERE id=?`,
			newRoll, classCode, secCode, f.ClassRoll, f.ClassID, f.SectionID, f.AcademicSessionID, f.StudentID); err != nil {
			sendError(w, 409, "Roll "+newRoll+" is already taken in this section")
			return
		}
	}

	if _, err := tx.Exec(`INSERT INTO student_class_assignments (student_id, class_id, section_id, academic_session_id, class_roll, is_current)
		VALUES (?, ?, ?, ?, ?, 1)
		ON CONFLICT (student_id, academic_session_id) DO UPDATE SET
		class_id = excluded.class_id, section_id = excluded.section_id, class_roll = excluded.class_roll, is_current = 1, updated_at = datetime('now')`,
		f.StudentID, f.ClassID, f.SectionID, f.AcademicSessionID, f.ClassRoll); err != nil {
		sendError(w, 409, "That class roll is already taken in the target section and session")
		return
	}

	if prevClassID == f.ClassID && prevClassID > 0 {
		tx.Exec(`UPDATE student_subject_assignments SET section_id = ? WHERE student_id = ? AND academic_session_id = ?`,
			f.SectionID, f.StudentID, f.AcademicSessionID)
	} else {
		tx.Exec(`DELETE FROM student_subject_assignments WHERE student_id = ? AND academic_session_id = ?`,
			f.StudentID, f.AcademicSessionID)
		tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
			SELECT ?, cs.subject_id, ?, ?, ? FROM class_subjects cs WHERE cs.class_id = ?`,
			f.StudentID, f.ClassID, f.SectionID, f.AcademicSessionID, f.ClassID)
	}

	insertAuditLogTx(tx, "ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "STUDENT_TRANSFERRED", "student", f.StudentID,
		fmt.Sprintf("Assigned/transferred student_id=%d to class_id=%d, section_id=%d, session_id=%d, class_roll=%d", f.StudentID, f.ClassID, f.SectionID, f.AcademicSessionID, f.ClassRoll))

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func adminPromoteStudents(w http.ResponseWriter, r *http.Request) {
	var f struct {
		FromSessionID int   `json:"from_session_id"`
		FromClassID   int   `json:"from_class_id"`
		FromSectionID int   `json:"from_section_id"`
		ToSessionID   int   `json:"to_session_id"`
		ToClassID     int   `json:"to_class_id"`
		ToSectionID   int   `json:"to_section_id"`
		StudentIDs    []int `json:"student_ids"`
	}
	if readJSON(r, &f) != nil || f.ToSessionID <= 0 || f.ToClassID <= 0 || f.ToSectionID <= 0 {
		sendError(w, 400, "Target session, class and section are required")
		return
	}

	var toClassCode, toSecCode, secClassID int
	if db.QueryRow("SELECT code FROM classes WHERE id = ?", f.ToClassID).Scan(&toClassCode) != nil {
		sendError(w, 404, "Target class not found")
		return
	}
	if db.QueryRow("SELECT class_id, code FROM sections WHERE id = ?", f.ToSectionID).Scan(&secClassID, &toSecCode) != nil || secClassID != f.ToClassID {
		sendError(w, 400, "Target section does not belong to target class")
		return
	}
	var sesExists int
	if db.QueryRow("SELECT 1 FROM academic_sessions WHERE id = ?", f.ToSessionID).Scan(&sesExists) != nil {
		sendError(w, 404, "Target academic session not found")
		return
	}

	ids := f.StudentIDs
	if len(ids) == 0 && f.FromSessionID > 0 && f.FromClassID > 0 && f.FromSectionID > 0 {
		rows, err := db.Query(`SELECT student_id FROM student_class_assignments
			WHERE academic_session_id = ? AND class_id = ? AND section_id = ? ORDER BY class_roll`,
			f.FromSessionID, f.FromClassID, f.FromSectionID)
		if err == nil {
			for rows.Next() {
				var sid int
				rows.Scan(&sid)
				ids = append(ids, sid)
			}
			rows.Close()
		}
	}
	if len(ids) == 0 {
		sendError(w, 400, "No students selected for promotion")
		return
	}

	studentWriteMu.Lock()
	defer studentWriteMu.Unlock()

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	isTargetActive := f.ToSessionID == activeSessionID()
	promoted := 0
	for _, sid := range ids {
		nextRoll, err := computeNextClassRoll(tx, f.ToSessionID, f.ToClassID, f.ToSectionID, toClassCode, toSecCode)
		if err != nil {
			sendError(w, 409, err.Error())
			return
		}
		if isTargetActive {
			tx.Exec("UPDATE student_class_assignments SET is_current = 0 WHERE student_id = ?", sid)
			newRoll := rollCode(toClassCode, toSecCode, nextRoll)
			if _, err := tx.Exec(`UPDATE students SET roll=?, class=?, section=?, class_roll=?, class_id=?, section_id=?, academic_session_id=? WHERE id=?`,
				newRoll, toClassCode, toSecCode, nextRoll, f.ToClassID, f.ToSectionID, f.ToSessionID, sid); err != nil {
				sendError(w, 409, "Roll conflict promoting student into "+newRoll)
				return
			}
		}
		isCurrent := 0
		if isTargetActive {
			isCurrent = 1
		}
		if _, err := tx.Exec(`INSERT INTO student_class_assignments (student_id, class_id, section_id, academic_session_id, class_roll, is_current)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (student_id, academic_session_id) DO UPDATE SET
			class_id = excluded.class_id, section_id = excluded.section_id, class_roll = excluded.class_roll, is_current = excluded.is_current, updated_at = datetime('now')`,
			sid, f.ToClassID, f.ToSectionID, f.ToSessionID, nextRoll, isCurrent); err != nil {
			sendError(w, 409, "Failed to assign promoted student")
			return
		}
		tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
			SELECT ?, cs.subject_id, ?, ?, ? FROM class_subjects cs WHERE cs.class_id = ?
			AND NOT EXISTS (SELECT 1 FROM student_subject_assignments ssa WHERE ssa.student_id = ? AND ssa.academic_session_id = ?)`,
			sid, f.ToClassID, f.ToSectionID, f.ToSessionID, f.ToClassID, sid, f.ToSessionID)
		promoted++
	}
	insertAuditLogTx(tx, "ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "STUDENTS_PROMOTED", "section", f.ToSectionID,
		fmt.Sprintf("Promoted %d student(s) to session_id=%d, class_id=%d, section_id=%d", promoted, f.ToSessionID, f.ToClassID, f.ToSectionID))
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "promoted": promoted})
}

// ===================== Teacher Class & Subject Assignments (Admin) =====================

type TeacherAssignmentDTO struct {
	ID                int    `json:"id"`
	TeacherID         int    `json:"teacher_id"`
	TeacherCode       string `json:"teacher_code"`
	TeacherName       string `json:"teacher_name"`
	ClassID           int    `json:"class_id"`
	ClassCode         int    `json:"class_code"`
	ClassName         string `json:"class_name"`
	SectionID         int    `json:"section_id"`
	SectionCode       int    `json:"section_code"`
	SectionName       string `json:"section_name"`
	SubjectID         int    `json:"subject_id"`
	SubjectName       string `json:"subject_name"`
	AcademicSessionID int    `json:"academic_session_id"`
	SessionName       string `json:"session_name"`
	IsClassTeacher    bool   `json:"is_class_teacher"`
}

func adminListAssignments(w http.ResponseWriter, r *http.Request) {
	where, args := []string{"1=1"}, []any{}
	if tid, err := strconv.Atoi(r.URL.Query().Get("teacher_id")); err == nil && tid > 0 {
		where, args = append(where, "tsa.teacher_id = ?"), append(args, tid)
	}
	if sesID, err := strconv.Atoi(r.URL.Query().Get("session_id")); err == nil && sesID > 0 {
		where, args = append(where, "tsa.academic_session_id = ?"), append(args, sesID)
	}
	if cid, err := strconv.Atoi(r.URL.Query().Get("class_id")); err == nil && cid > 0 {
		where, args = append(where, "tsa.class_id = ?"), append(args, cid)
	}
	if sid, err := strconv.Atoi(r.URL.Query().Get("section_id")); err == nil && sid > 0 {
		where, args = append(where, "tsa.section_id = ?"), append(args, sid)
	}

	rows, err := db.Query(`SELECT tsa.id, tsa.teacher_id, COALESCE(t.teacher_code, ''), t.name,
		tsa.class_id, c.code, c.name, tsa.section_id, sec.code, sec.name,
		tsa.subject_id, sub.name, tsa.academic_session_id, ses.name,
		COALESCE((SELECT tca.is_class_teacher FROM teacher_class_assignments tca
			WHERE tca.teacher_id = tsa.teacher_id AND tca.class_id = tsa.class_id
			AND tca.section_id = tsa.section_id AND tca.academic_session_id = tsa.academic_session_id LIMIT 1), 0)
		FROM teacher_subject_assignments tsa
		JOIN teachers t ON t.id = tsa.teacher_id
		JOIN classes c ON c.id = tsa.class_id
		JOIN sections sec ON sec.id = tsa.section_id
		JOIN subjects sub ON sub.id = tsa.subject_id
		JOIN academic_sessions ses ON ses.id = tsa.academic_session_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY ses.is_active DESC, c.code, sec.code, sub.name, t.name`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []TeacherAssignmentDTO{}
	for rows.Next() {
		var a TeacherAssignmentDTO
		var ct int
		rows.Scan(&a.ID, &a.TeacherID, &a.TeacherCode, &a.TeacherName,
			&a.ClassID, &a.ClassCode, &a.ClassName, &a.SectionID, &a.SectionCode, &a.SectionName,
			&a.SubjectID, &a.SubjectName, &a.AcademicSessionID, &a.SessionName, &ct)
		a.IsClassTeacher = ct == 1
		list = append(list, a)
	}
	sendJSON(w, 200, list)
}

func adminGetTeacherAssignments(w http.ResponseWriter, r *http.Request) {
	tid, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || tid <= 0 {
		sendError(w, 400, "Invalid teacher ID")
		return
	}
	rows, err := db.Query(`SELECT tsa.id, tsa.teacher_id, COALESCE(t.teacher_code, ''), t.name,
		tsa.class_id, c.code, c.name, tsa.section_id, sec.code, sec.name,
		tsa.subject_id, sub.name, tsa.academic_session_id, ses.name,
		COALESCE((SELECT tca.is_class_teacher FROM teacher_class_assignments tca
			WHERE tca.teacher_id = tsa.teacher_id AND tca.class_id = tsa.class_id
			AND tca.section_id = tsa.section_id AND tca.academic_session_id = tsa.academic_session_id LIMIT 1), 0)
		FROM teacher_subject_assignments tsa
		JOIN teachers t ON t.id = tsa.teacher_id
		JOIN classes c ON c.id = tsa.class_id
		JOIN sections sec ON sec.id = tsa.section_id
		JOIN subjects sub ON sub.id = tsa.subject_id
		JOIN academic_sessions ses ON ses.id = tsa.academic_session_id
		WHERE tsa.teacher_id = ?
		ORDER BY ses.is_active DESC, c.code, sec.code, sub.name`, tid)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []TeacherAssignmentDTO{}
	for rows.Next() {
		var a TeacherAssignmentDTO
		var ct int
		rows.Scan(&a.ID, &a.TeacherID, &a.TeacherCode, &a.TeacherName,
			&a.ClassID, &a.ClassCode, &a.ClassName, &a.SectionID, &a.SectionCode, &a.SectionName,
			&a.SubjectID, &a.SubjectName, &a.AcademicSessionID, &a.SessionName, &ct)
		a.IsClassTeacher = ct == 1
		list = append(list, a)
	}
	sendJSON(w, 200, list)
}

func adminAddAssignment(w http.ResponseWriter, r *http.Request) {
	var f struct {
		TeacherID         int   `json:"teacher_id"`
		ClassID           int   `json:"class_id"`
		SectionID         int   `json:"section_id"`
		SubjectID         int   `json:"subject_id"`
		AcademicSessionID int   `json:"academic_session_id"`
		IsClassTeacher    bool  `json:"is_class_teacher"`
		EnrollStudents    *bool `json:"enroll_students"`
	}
	if readJSON(r, &f) != nil || f.TeacherID <= 0 || f.ClassID <= 0 || f.SectionID <= 0 || f.SubjectID <= 0 {
		sendError(w, 400, "Teacher, class, section and subject are required")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = activeSessionID()
	}

	var exists int
	if db.QueryRow("SELECT 1 FROM teachers WHERE id = ?", f.TeacherID).Scan(&exists) != nil {
		sendError(w, 404, "Teacher not found")
		return
	}
	var secClassID int
	if db.QueryRow("SELECT class_id FROM sections WHERE id = ?", f.SectionID).Scan(&secClassID) != nil || secClassID != f.ClassID {
		sendError(w, 400, "Selected section does not belong to the selected class")
		return
	}
	if db.QueryRow("SELECT 1 FROM subjects WHERE id = ?", f.SubjectID).Scan(&exists) != nil {
		sendError(w, 404, "Subject not found")
		return
	}
	if db.QueryRow("SELECT 1 FROM academic_sessions WHERE id = ?", f.AcademicSessionID).Scan(&exists) != nil {
		sendError(w, 404, "Academic session not found")
		return
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	ct := 0
	if f.IsClassTeacher {
		ct = 1
	}
	if _, err := tx.Exec(`INSERT INTO teacher_class_assignments (teacher_id, class_id, section_id, academic_session_id, is_class_teacher)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (teacher_id, class_id, section_id, academic_session_id)
		DO UPDATE SET is_class_teacher = MAX(teacher_class_assignments.is_class_teacher, excluded.is_class_teacher)`,
		f.TeacherID, f.ClassID, f.SectionID, f.AcademicSessionID, ct); err != nil {
		sendError(w, 500, "Failed to assign class and section")
		return
	}

	res, err := tx.Exec(`INSERT INTO teacher_subject_assignments (teacher_id, class_id, section_id, subject_id, academic_session_id)
		VALUES (?, ?, ?, ?, ?)`, f.TeacherID, f.ClassID, f.SectionID, f.SubjectID, f.AcademicSessionID)
	if err != nil {
		sendError(w, 409, "This teacher is already assigned to this class, section, subject and session")
		return
	}
	id, _ := res.LastInsertId()

	if f.EnrollStudents == nil || *f.EnrollStudents {
		var existingEnroll int
		tx.QueryRow(`SELECT COUNT(*) FROM student_subject_assignments
			WHERE academic_session_id = ? AND class_id = ? AND section_id = ? AND subject_id = ?`,
			f.AcademicSessionID, f.ClassID, f.SectionID, f.SubjectID).Scan(&existingEnroll)
		if existingEnroll == 0 {
			tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
				SELECT sca.student_id, ?, sca.class_id, sca.section_id, sca.academic_session_id
				FROM student_class_assignments sca
				WHERE sca.academic_session_id = ? AND sca.class_id = ? AND sca.section_id = ?`,
				f.SubjectID, f.AcademicSessionID, f.ClassID, f.SectionID)
		}
	}

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 201, map[string]any{"id": id, "ok": true})
}

func adminDeleteAssignment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid assignment ID")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	var tid, cid, sid, sesID int
	if err := tx.QueryRow("SELECT teacher_id, class_id, section_id, academic_session_id FROM teacher_subject_assignments WHERE id = ?", id).
		Scan(&tid, &cid, &sid, &sesID); err != nil {
		sendError(w, 404, "Assignment not found")
		return
	}
	tx.Exec("DELETE FROM teacher_subject_assignments WHERE id = ?", id)

	var remaining int
	tx.QueryRow(`SELECT COUNT(*) FROM teacher_subject_assignments
		WHERE teacher_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?`,
		tid, cid, sid, sesID).Scan(&remaining)
	if remaining == 0 {
		tx.Exec(`DELETE FROM teacher_class_assignments
			WHERE teacher_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ? AND is_class_teacher = 0`,
			tid, cid, sid, sesID)
	}
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

// ===================== Student Course Enrollments (Admin) =====================

type StudentCourseEnrollmentDTO struct {
	ID                int    `json:"id"`
	StudentID         int    `json:"student_id"`
	StudentRoll       string `json:"student_roll"`
	StudentName       string `json:"student_name"`
	ClassRoll         int    `json:"class_roll"`
	SubjectID         int    `json:"subject_id"`
	SubjectName       string `json:"subject_name"`
	SubjectCode       string `json:"subject_code"`
	ClassID           int    `json:"class_id"`
	ClassName         string `json:"class_name"`
	SectionID         int    `json:"section_id"`
	SectionName       string `json:"section_name"`
	AcademicSessionID int    `json:"academic_session_id"`
	SessionName       string `json:"session_name"`
	TeacherID         int    `json:"teacher_id"`
	TeacherName       string `json:"teacher_name"`
}

func adminListStudentCourses(w http.ResponseWriter, r *http.Request) {
	where, args := []string{"1=1"}, []any{}
	if sesID, err := strconv.Atoi(r.URL.Query().Get("session_id")); err == nil && sesID > 0 {
		where, args = append(where, "ssa.academic_session_id = ?"), append(args, sesID)
	}
	if cid, err := strconv.Atoi(r.URL.Query().Get("class_id")); err == nil && cid > 0 {
		where, args = append(where, "ssa.class_id = ?"), append(args, cid)
	}
	if sid, err := strconv.Atoi(r.URL.Query().Get("section_id")); err == nil && sid > 0 {
		where, args = append(where, "ssa.section_id = ?"), append(args, sid)
	}
	if subID, err := strconv.Atoi(r.URL.Query().Get("subject_id")); err == nil && subID > 0 {
		where, args = append(where, "ssa.subject_id = ?"), append(args, subID)
	}
	if stuID, err := strconv.Atoi(r.URL.Query().Get("student_id")); err == nil && stuID > 0 {
		where, args = append(where, "ssa.student_id = ?"), append(args, stuID)
	}

	rows, err := db.Query(`SELECT ssa.id, ssa.student_id, st.roll, st.name, st.class_roll,
		ssa.subject_id, sub.name, sub.code,
		ssa.class_id, c.name, ssa.section_id, sec.name,
		ssa.academic_session_id, ses.name,
		COALESCE(ssa.teacher_id, tsa.teacher_id, 0), COALESCE(t.name, '')
		FROM student_subject_assignments ssa
		JOIN students st ON st.id = ssa.student_id
		JOIN subjects sub ON sub.id = ssa.subject_id
		JOIN classes c ON c.id = ssa.class_id
		JOIN sections sec ON sec.id = ssa.section_id
		JOIN academic_sessions ses ON ses.id = ssa.academic_session_id
		LEFT JOIN teacher_subject_assignments tsa ON tsa.id = (
			SELECT tsa2.id FROM teacher_subject_assignments tsa2
			WHERE tsa2.class_id = ssa.class_id AND tsa2.section_id = ssa.section_id
			  AND tsa2.subject_id = ssa.subject_id AND tsa2.academic_session_id = ssa.academic_session_id
			ORDER BY tsa2.id ASC LIMIT 1
		)
		LEFT JOIN teachers t ON t.id = COALESCE(ssa.teacher_id, tsa.teacher_id)
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY ses.is_active DESC, c.code, sec.code, st.class_roll, sub.name`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []StudentCourseEnrollmentDTO{}
	for rows.Next() {
		var dto StudentCourseEnrollmentDTO
		rows.Scan(&dto.ID, &dto.StudentID, &dto.StudentRoll, &dto.StudentName, &dto.ClassRoll,
			&dto.SubjectID, &dto.SubjectName, &dto.SubjectCode,
			&dto.ClassID, &dto.ClassName, &dto.SectionID, &dto.SectionName,
			&dto.AcademicSessionID, &dto.SessionName, &dto.TeacherID, &dto.TeacherName)
		list = append(list, dto)
	}
	sendJSON(w, 200, list)
}

func adminAddStudentCourse(w http.ResponseWriter, r *http.Request) {
	var f struct {
		StudentID         int `json:"student_id"`
		SubjectID         int `json:"subject_id"`
		AcademicSessionID int `json:"academic_session_id"`
		TeacherID         int `json:"teacher_id"`
	}
	if readJSON(r, &f) != nil || f.StudentID <= 0 || f.SubjectID <= 0 {
		sendError(w, 400, "student_id and subject_id are required")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = activeSessionID()
	}

	var classID, sectionID int
	if err := db.QueryRow(`SELECT class_id, section_id FROM student_class_assignments
		WHERE student_id = ? AND academic_session_id = ?`, f.StudentID, f.AcademicSessionID).
		Scan(&classID, &sectionID); err != nil {
		sendError(w, 404, "Student is not assigned to a class/section in this academic session")
		return
	}
	var exists int
	if db.QueryRow("SELECT 1 FROM subjects WHERE id = ?", f.SubjectID).Scan(&exists) != nil {
		sendError(w, 404, "Course / subject not found")
		return
	}
	var teacherParam any = nil
	if f.TeacherID > 0 {
		if db.QueryRow("SELECT 1 FROM teachers WHERE id = ?", f.TeacherID).Scan(&exists) != nil {
			sendError(w, 404, "Teacher not found")
			return
		}
		teacherParam = f.TeacherID
	}

	res, err := db.Exec(`INSERT INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id, teacher_id)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (student_id, subject_id, academic_session_id) DO UPDATE SET
		class_id = excluded.class_id, section_id = excluded.section_id, teacher_id = COALESCE(excluded.teacher_id, student_subject_assignments.teacher_id)`,
		f.StudentID, f.SubjectID, classID, sectionID, f.AcademicSessionID, teacherParam)
	if err != nil {
		sendError(w, 500, "Failed to enroll student in course")
		return
	}
	id, _ := res.LastInsertId()
	if id == 0 {
		db.QueryRow("SELECT id FROM student_subject_assignments WHERE student_id = ? AND subject_id = ? AND academic_session_id = ?",
			f.StudentID, f.SubjectID, f.AcademicSessionID).Scan(&id)
	}
	sendJSON(w, 201, map[string]any{"id": id, "ok": true})
}

func adminDeleteStudentCourse(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid enrollment ID")
		return
	}
	res, _ := db.Exec("DELETE FROM student_subject_assignments WHERE id = ?", id)
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Course enrollment not found")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func adminSetStudentCourses(w http.ResponseWriter, r *http.Request) {
	s, err := findStudent(r.PathValue("roll"))
	if err != nil {
		sendError(w, 404, "Student not found")
		return
	}
	var f struct {
		AcademicSessionID int   `json:"academic_session_id"`
		SubjectIDs        []int `json:"subject_ids"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = s.AcademicSessionID
	}
	var classID, sectionID int
	if err := db.QueryRow(`SELECT class_id, section_id FROM student_class_assignments
		WHERE student_id = ? AND academic_session_id = ?`, s.ID, f.AcademicSessionID).
		Scan(&classID, &sectionID); err != nil {
		sendError(w, 400, "Student is not assigned to a class and section in this session")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	tx.Exec("DELETE FROM student_subject_assignments WHERE student_id = ? AND academic_session_id = ?", s.ID, f.AcademicSessionID)
	for _, subID := range f.SubjectIDs {
		if subID > 0 {
			tx.Exec(`INSERT OR IGNORE INTO student_subject_assignments (student_id, subject_id, class_id, section_id, academic_session_id)
				VALUES (?, ?, ?, ?, ?)`, s.ID, subID, classID, sectionID, f.AcademicSessionID)
		}
	}
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "enrolled_count": len(f.SubjectIDs)})
}

type AttendanceRecordDTO struct {
	ID                  int    `json:"id"`
	StudentID           int    `json:"student_id"`
	StudentRoll         string `json:"student_roll"`
	StudentName         string `json:"student_name"`
	ClassRoll           int    `json:"class_roll"`
	ClassID             int    `json:"class_id"`
	ClassName           string `json:"class_name"`
	SectionID           int    `json:"section_id"`
	SectionName         string `json:"section_name"`
	TeacherID           int    `json:"teacher_id"`
	TeacherName         string `json:"teacher_name"`
	SubjectID           int    `json:"subject_id"`
	SubjectName         string `json:"subject_name"`
	AcademicSessionID   int    `json:"academic_session_id"`
	SessionName         string `json:"session_name"`
	AttendanceSessionID int    `json:"attendance_session_id"`
	AttendanceDate      string `json:"attendance_date"`
	Status              string `json:"status"`
	VerificationMethod  string `json:"verification_method"`
	AttendanceTime      string `json:"attendance_time"`
	ModifiedBy          int    `json:"modified_by"`
	Remarks             string `json:"remarks"`
}

func adminListAttendance(w http.ResponseWriter, r *http.Request) {
	expireOverdueAttendanceSessions()
	where, args := []string{"1=1"}, []any{}
	if sesID, err := strconv.Atoi(r.URL.Query().Get("session_id")); err == nil && sesID > 0 {
		where, args = append(where, "a.academic_session_id = ?"), append(args, sesID)
	}
	if cid, err := strconv.Atoi(r.URL.Query().Get("class_id")); err == nil && cid > 0 {
		where, args = append(where, "a.class_id = ?"), append(args, cid)
	}
	if sid, err := strconv.Atoi(r.URL.Query().Get("section_id")); err == nil && sid > 0 {
		where, args = append(where, "a.section_id = ?"), append(args, sid)
	}
	if subID, err := strconv.Atoi(r.URL.Query().Get("subject_id")); err == nil && subID > 0 {
		where, args = append(where, "a.subject_id = ?"), append(args, subID)
	}
	if d := strings.TrimSpace(r.URL.Query().Get("date")); d != "" {
		where, args = append(where, "a.attendance_date = ?"), append(args, d)
	}
	if from := strings.TrimSpace(r.URL.Query().Get("from")); from != "" {
		where, args = append(where, "a.attendance_date >= ?"), append(args, from)
	}
	if to := strings.TrimSpace(r.URL.Query().Get("to")); to != "" {
		where, args = append(where, "a.attendance_date <= ?"), append(args, to)
	}

	rows, err := db.Query(`SELECT a.id, a.student_id, s.roll, s.name, s.class_roll,
		a.class_id, c.name, a.section_id, sec.name,
		COALESCE(a.teacher_id, 0), COALESCE(t.name, CASE WHEN a.taken_by_admin = 1 THEN 'Admin' ELSE '-' END),
		COALESCE(a.subject_id, 0), COALESCE(sub.name, 'Daily Attendance'),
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
		ORDER BY a.attendance_date DESC, c.code, sec.code, s.class_roll`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []AttendanceRecordDTO{}
	for rows.Next() {
		var rec AttendanceRecordDTO
		rows.Scan(&rec.ID, &rec.StudentID, &rec.StudentRoll, &rec.StudentName, &rec.ClassRoll,
			&rec.ClassID, &rec.ClassName, &rec.SectionID, &rec.SectionName,
			&rec.TeacherID, &rec.TeacherName, &rec.SubjectID, &rec.SubjectName,
			&rec.AcademicSessionID, &rec.SessionName, &rec.AttendanceSessionID,
			&rec.AttendanceDate, &rec.Status, &rec.VerificationMethod,
			&rec.AttendanceTime, &rec.ModifiedBy, &rec.Remarks)
		list = append(list, rec)
	}
	sendJSON(w, 200, list)
}

func adminSaveAttendance(w http.ResponseWriter, r *http.Request) {
	var f struct {
		AcademicSessionID int `json:"academic_session_id"`
		ClassID           int `json:"class_id"`
		SectionID         int `json:"section_id"`
		SubjectID         int `json:"subject_id"`
		AttendanceDate    string `json:"attendance_date"`
		Records           []struct {
			StudentID int    `json:"student_id"`
			Status    string `json:"status"`
			Remarks   string `json:"remarks"`
		} `json:"records"`
	}
	if readJSON(r, &f) != nil || f.ClassID <= 0 || f.SectionID <= 0 || strings.TrimSpace(f.AttendanceDate) == "" || len(f.Records) == 0 {
		sendError(w, 400, "Session, class, section, date and attendance records are required")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = activeSessionID()
	}
	var secClassID int
	if db.QueryRow("SELECT class_id FROM sections WHERE id = ?", f.SectionID).Scan(&secClassID) != nil || secClassID != f.ClassID {
		sendError(w, 400, "Invalid class/section combination")
		return
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	var subParam any = nil
	if f.SubjectID > 0 {
		subParam = f.SubjectID
	}

	for _, rec := range f.Records {
		if !validAttendanceStatus(rec.Status) {
			sendError(w, 400, "Invalid attendance status: "+rec.Status)
			return
		}
		var enrolled int
		if tx.QueryRow(`SELECT COUNT(*) FROM student_class_assignments
			WHERE student_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?`,
			rec.StudentID, f.ClassID, f.SectionID, f.AcademicSessionID).Scan(&enrolled) != nil || enrolled == 0 {
			sendError(w, 400, fmt.Sprintf("Student %d does not belong to the selected class and section", rec.StudentID))
			return
		}
		var existingID, existingSessionID int
		var existingStatus, existingMethod string
		_ = tx.QueryRow(`SELECT id, status, verification_method, COALESCE(attendance_session_id, 0) FROM attendance
			WHERE student_id = ? AND attendance_date = ? AND academic_session_id = ? AND COALESCE(subject_id, 0) = ?
			ORDER BY id DESC LIMIT 1`,
			rec.StudentID, f.AttendanceDate, f.AcademicSessionID, f.SubjectID).Scan(&existingID, &existingStatus, &existingMethod, &existingSessionID)

		if existingID > 0 {
			if _, err := tx.Exec(`UPDATE attendance SET status = ?, verification_method = 'MANUAL_ADMIN', remarks = ?,
				class_id = ?, section_id = ?, taken_by_admin = 1, verified_at = datetime('now'), updated_at = datetime('now')
				WHERE id = ?`,
				rec.Status, strings.TrimSpace(rec.Remarks), f.ClassID, f.SectionID, existingID); err != nil {
				sendError(w, 500, "Failed to update attendance")
				return
			}
			if existingStatus != rec.Status || existingMethod != "MANUAL_ADMIN" {
				var sesArg any = nil
				if existingSessionID > 0 {
					sesArg = existingSessionID
				}
				tx.Exec(`INSERT INTO attendance_edit_history (
						attendance_id, student_id, attendance_session_id, teacher_id, edited_by_role, edited_by_label,
						previous_status, new_status, previous_method, new_method, remarks
					) VALUES (?, ?, ?, NULL, 'ADMIN', ?, ?, ?, ?, 'MANUAL_ADMIN', ?)`,
					existingID, rec.StudentID, sesArg, getEnv("ADMIN_USERNAME", "admin"), existingStatus, rec.Status, existingMethod, strings.TrimSpace(rec.Remarks))
			}
		} else {
			if _, err := tx.Exec(`INSERT INTO attendance
				(student_id, class_id, section_id, teacher_id, subject_id, academic_session_id, attendance_date, status, verification_method, verified_at, remarks, taken_by_admin, created_at, updated_at)
				VALUES (?, ?, ?, NULL, ?, ?, ?, ?, 'MANUAL_ADMIN', datetime('now'), ?, 1, datetime('now'), datetime('now'))`,
				rec.StudentID, f.ClassID, f.SectionID, subParam, f.AcademicSessionID, f.AttendanceDate, rec.Status, strings.TrimSpace(rec.Remarks)); err != nil {
				sendError(w, 500, "Failed to save attendance")
				return
			}
		}
	}
	insertAuditLogTx(tx, "ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "ADMIN_ATTENDANCE_SAVED", "section", f.SectionID,
		fmt.Sprintf("Saved %d attendance records for class_id=%d, section_id=%d, date=%s", len(f.Records), f.ClassID, f.SectionID, f.AttendanceDate))
	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "saved": len(f.Records)})
}

func adminAttendanceReports(w http.ResponseWriter, r *http.Request) {
	expireOverdueAttendanceSessions()
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}
	cid, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	sid, _ := strconv.Atoi(r.URL.Query().Get("section_id"))
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))

	dateWhere, dateArgs := "", []any{}
	if from != "" {
		dateWhere += " AND a.attendance_date >= ?"
		dateArgs = append(dateArgs, from)
	}
	if to != "" {
		dateWhere += " AND a.attendance_date <= ?"
		dateArgs = append(dateArgs, to)
	}

	secWhere, secArgs := []string{"sca.academic_session_id = ?"}, []any{sesID}
	if cid > 0 {
		secWhere, secArgs = append(secWhere, "sca.class_id = ?"), append(secArgs, cid)
	}
	if sid > 0 {
		secWhere, secArgs = append(secWhere, "sca.section_id = ?"), append(secArgs, sid)
	}

	// Class-wise summary
	type classSummary struct {
		ClassID      int     `json:"class_id"`
		ClassName    string  `json:"class_name"`
		TotalRecords int     `json:"total_records"`
		Present      int     `json:"present"`
		Absent       int     `json:"absent"`
		Late         int     `json:"late"`
		Leave        int     `json:"leave"`
		Percentage   float64 `json:"percentage"`
	}
	clsQueryArgs := append([]any{}, dateArgs...)
	clsQueryArgs = append(clsQueryArgs, secArgs...)
	cRows, err := db.Query(`SELECT c.id, c.name,
		COUNT(a.id),
		COALESCE(SUM(CASE WHEN a.status = 'Present' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Absent' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Late' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Leave' THEN 1 ELSE 0 END), 0)
		FROM student_class_assignments sca
		JOIN classes c ON c.id = sca.class_id
		LEFT JOIN attendance a ON a.student_id = sca.student_id AND a.academic_session_id = sca.academic_session_id
			AND a.class_id = sca.class_id AND a.section_id = sca.section_id `+dateWhere+`
		WHERE `+strings.Join(secWhere, " AND ")+`
		GROUP BY c.id
		ORDER BY c.code`, clsQueryArgs...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	classes := []classSummary{}
	for cRows.Next() {
		var cs classSummary
		cRows.Scan(&cs.ClassID, &cs.ClassName, &cs.TotalRecords, &cs.Present, &cs.Absent, &cs.Late, &cs.Leave)
		if cs.TotalRecords > 0 {
			cs.Percentage = round2(float64(cs.Present) * 100 / float64(cs.TotalRecords))
		}
		classes = append(classes, cs)
	}
	cRows.Close()

	// Section-wise summary
	type sectionSummary struct {
		ClassID      int     `json:"class_id"`
		ClassName    string  `json:"class_name"`
		SectionID    int     `json:"section_id"`
		SectionName  string  `json:"section_name"`
		TotalRecords int     `json:"total_records"`
		Present      int     `json:"present"`
		Absent       int     `json:"absent"`
		Late         int     `json:"late"`
		Leave        int     `json:"leave"`
		Percentage   float64 `json:"percentage"`
	}
	secQueryArgs := append([]any{}, dateArgs...)
	secQueryArgs = append(secQueryArgs, secArgs...)
	sRows, err := db.Query(`SELECT c.id, c.name, sec.id, sec.name,
		COUNT(a.id),
		COALESCE(SUM(CASE WHEN a.status = 'Present' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Absent' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Late' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Leave' THEN 1 ELSE 0 END), 0)
		FROM student_class_assignments sca
		JOIN classes c ON c.id = sca.class_id
		JOIN sections sec ON sec.id = sca.section_id
		LEFT JOIN attendance a ON a.student_id = sca.student_id AND a.academic_session_id = sca.academic_session_id
			AND a.class_id = sca.class_id AND a.section_id = sca.section_id `+dateWhere+`
		WHERE `+strings.Join(secWhere, " AND ")+`
		GROUP BY c.id, sec.id
		ORDER BY c.code, sec.code`, secQueryArgs...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sections := []sectionSummary{}
	for sRows.Next() {
		var s sectionSummary
		sRows.Scan(&s.ClassID, &s.ClassName, &s.SectionID, &s.SectionName, &s.TotalRecords, &s.Present, &s.Absent, &s.Late, &s.Leave)
		if s.TotalRecords > 0 {
			s.Percentage = round2(float64(s.Present) * 100 / float64(s.TotalRecords))
		}
		sections = append(sections, s)
	}
	sRows.Close()

	// Student-wise summary
	type studentSummary struct {
		StudentID   int     `json:"student_id"`
		Roll        string  `json:"roll"`
		Name        string  `json:"name"`
		ClassName   string  `json:"class_name"`
		SectionName string  `json:"section_name"`
		Total       int     `json:"total_classes"`
		Present     int     `json:"total_present"`
		Absent      int     `json:"total_absent"`
		Late        int     `json:"total_late"`
		Leave       int     `json:"total_leave"`
		Percentage  float64 `json:"attendance_percentage"`
	}
	stuQueryArgs := append([]any{}, dateArgs...)
	stuQueryArgs = append(stuQueryArgs, secArgs...)
	stRows, err := db.Query(`SELECT st.id, st.roll, st.name, c.name, sec.name,
		COUNT(a.id),
		COALESCE(SUM(CASE WHEN a.status = 'Present' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Absent' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Late' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Leave' THEN 1 ELSE 0 END), 0)
		FROM student_class_assignments sca
		JOIN students st ON st.id = sca.student_id
		JOIN classes c ON c.id = sca.class_id
		JOIN sections sec ON sec.id = sca.section_id
		LEFT JOIN attendance a ON a.student_id = sca.student_id AND a.academic_session_id = sca.academic_session_id
			AND a.class_id = sca.class_id AND a.section_id = sca.section_id `+dateWhere+`
		WHERE `+strings.Join(secWhere, " AND ")+`
		GROUP BY st.id, c.id, sec.id
		ORDER BY c.code, sec.code, sca.class_roll`, stuQueryArgs...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	students := []studentSummary{}
	for stRows.Next() {
		var s studentSummary
		stRows.Scan(&s.StudentID, &s.Roll, &s.Name, &s.ClassName, &s.SectionName, &s.Total, &s.Present, &s.Absent, &s.Late, &s.Leave)
		if s.Total > 0 {
			s.Percentage = round2(float64(s.Present) * 100 / float64(s.Total))
		}
		students = append(students, s)
	}
	stRows.Close()

	sendJSON(w, 200, map[string]any{"classes": classes, "sections": sections, "students": students})
}

func adminGetAttendanceSettings(w http.ResponseWriter, r *http.Request) {
	var editAtt, editMarks string
	db.QueryRow("SELECT COALESCE((SELECT value FROM settings WHERE key = 'teacher_can_edit_attendance'), '1')").Scan(&editAtt)
	db.QueryRow("SELECT COALESCE((SELECT value FROM settings WHERE key = 'teacher_can_edit_marks'), '1')").Scan(&editMarks)
	sendJSON(w, 200, map[string]bool{
		"teacher_can_edit_attendance": editAtt == "1",
		"teacher_can_edit_marks":      editMarks == "1",
	})
}

func adminSaveAttendanceSettings(w http.ResponseWriter, r *http.Request) {
	var f struct {
		TeacherCanEditAttendance *bool `json:"teacher_can_edit_attendance"`
		TeacherCanEditMarks      *bool `json:"teacher_can_edit_marks"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	if f.TeacherCanEditAttendance != nil {
		val := "0"
		if *f.TeacherCanEditAttendance {
			val = "1"
		}
		db.Exec(`INSERT INTO settings (key, value) VALUES ('teacher_can_edit_attendance', ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, val)
	}
	if f.TeacherCanEditMarks != nil {
		val := "0"
		if *f.TeacherCanEditMarks {
			val = "1"
		}
		db.Exec(`INSERT INTO settings (key, value) VALUES ('teacher_can_edit_marks', ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, val)
	}
	adminGetAttendanceSettings(w, r)
}

// ===================== Examinations & Examination Marks (Admin) =====================

type ExaminationDTO struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	ExamType          string `json:"exam_type"`
	AcademicSessionID int    `json:"academic_session_id"`
	SessionName       string `json:"session_name"`
	Held              string `json:"held"`
	MaxMarks          int    `json:"max_marks"`
}

func validExamType(t string) bool {
	switch t {
	case "Class Test", "Quiz", "Assignment", "Midterm Examination", "Final Examination":
		return true
	default:
		return false
	}
}

func adminListExaminations(w http.ResponseWriter, r *http.Request) {
	where, args := "1=1", []any{}
	if sesID, err := strconv.Atoi(r.URL.Query().Get("session_id")); err == nil && sesID > 0 {
		where = "e.academic_session_id = ?"
		args = append(args, sesID)
	}
	rows, err := db.Query(`SELECT e.id, e.name, e.exam_type, e.academic_session_id, ses.name, e.held, e.max_marks
		FROM examinations e JOIN academic_sessions ses ON ses.id = e.academic_session_id
		WHERE `+where+` ORDER BY ses.is_active DESC, e.id DESC`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []ExaminationDTO{}
	for rows.Next() {
		var e ExaminationDTO
		rows.Scan(&e.ID, &e.Name, &e.ExamType, &e.AcademicSessionID, &e.SessionName, &e.Held, &e.MaxMarks)
		list = append(list, e)
	}
	sendJSON(w, 200, list)
}

func adminAddExamination(w http.ResponseWriter, r *http.Request) {
	var f struct {
		Name              string `json:"name"`
		ExamType          string `json:"exam_type"`
		AcademicSessionID int    `json:"academic_session_id"`
		Held              string `json:"held"`
		MaxMarks          int    `json:"max_marks"`
	}
	if readJSON(r, &f) != nil || strings.TrimSpace(f.Name) == "" || !validExamType(f.ExamType) {
		sendError(w, 400, "Examination name and valid exam type are required")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = activeSessionID()
	}
	if f.MaxMarks <= 0 {
		f.MaxMarks = 100
	}
	res, err := db.Exec(`INSERT INTO examinations (name, exam_type, academic_session_id, held, max_marks)
		VALUES (?, ?, ?, ?, ?)`, strings.TrimSpace(f.Name), f.ExamType, f.AcademicSessionID, strings.TrimSpace(f.Held), f.MaxMarks)
	if err != nil {
		sendError(w, 409, "An examination with this name and type already exists in this session")
		return
	}
	id, _ := res.LastInsertId()
	sendJSON(w, 201, map[string]any{"id": id, "ok": true})
}

func adminDeleteExamination(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid examination ID")
		return
	}
	res, _ := db.Exec("DELETE FROM examinations WHERE id = ?", id)
	if n, _ := res.RowsAffected(); n == 0 {
		sendError(w, 404, "Examination not found")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

type ExaminationMarkDTO struct {
	ID                int     `json:"id"`
	ExaminationID     int     `json:"examination_id"`
	ExaminationName   string  `json:"examination_name"`
	ExamType          string  `json:"exam_type"`
	StudentID         int     `json:"student_id"`
	StudentRoll       string  `json:"student_roll"`
	StudentName       string  `json:"student_name"`
	ClassID           int     `json:"class_id"`
	ClassName         string  `json:"class_name"`
	SectionID         int     `json:"section_id"`
	SectionName       string  `json:"section_name"`
	SubjectID         int     `json:"subject_id"`
	SubjectName       string  `json:"subject_name"`
	TeacherID         int     `json:"teacher_id"`
	TeacherName       string  `json:"teacher_name"`
	AcademicSessionID int     `json:"academic_session_id"`
	SessionName       string  `json:"session_name"`
	ObtainedMarks     float64 `json:"obtained_marks"`
	MaxMarks          int     `json:"max_marks"`
	Percentage        float64 `json:"percentage"`
	Grade             string  `json:"grade"`
	GradePoint        float64 `json:"grade_point"`
	Remarks           string  `json:"remarks"`
	UpdatedAt         string  `json:"updated_at"`
}

func adminListExaminationMarks(w http.ResponseWriter, r *http.Request) {
	where, args := []string{"1=1"}, []any{}
	if sesID, err := strconv.Atoi(r.URL.Query().Get("session_id")); err == nil && sesID > 0 {
		where, args = append(where, "em.academic_session_id = ?"), append(args, sesID)
	}
	if cid, err := strconv.Atoi(r.URL.Query().Get("class_id")); err == nil && cid > 0 {
		where, args = append(where, "em.class_id = ?"), append(args, cid)
	}
	if sid, err := strconv.Atoi(r.URL.Query().Get("section_id")); err == nil && sid > 0 {
		where, args = append(where, "em.section_id = ?"), append(args, sid)
	}
	if subID, err := strconv.Atoi(r.URL.Query().Get("subject_id")); err == nil && subID > 0 {
		where, args = append(where, "em.subject_id = ?"), append(args, subID)
	}
	if examID, err := strconv.Atoi(r.URL.Query().Get("examination_id")); err == nil && examID > 0 {
		where, args = append(where, "em.examination_id = ?"), append(args, examID)
	}
	if examType := strings.TrimSpace(r.URL.Query().Get("exam_type")); examType != "" {
		where, args = append(where, "e.exam_type = ?"), append(args, examType)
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
		ORDER BY e.id DESC, c.code, sec.code, s.class_roll, sub.name`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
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
	sendJSON(w, 200, list)
}

func validAttendanceStatus(s string) bool {
	switch s {
	case "Present", "Absent", "Late", "Leave":
		return true
	default:
		return false
	}
}

func computeGradeFromMarks(obtained float64, maxMarks int) (float64, string, float64) {
	if maxMarks <= 0 {
		maxMarks = 100
	}
	pct := round2(obtained * 100 / float64(maxMarks))
	g, pt := gradeFor(int(math.Round(pct)))
	return pct, g, pt
}
