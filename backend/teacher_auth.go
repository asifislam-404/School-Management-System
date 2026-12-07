package main

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
)

// Teacher authentication and session management.
// Teachers log in using their auto-generated Teacher ID (e.g. TCH-0001) or email, plus password.

const teacherCookie = "tkni_teacher"

type TeacherAccount struct {
	ID            int    `json:"id"`
	TeacherCode   string `json:"teacher_code"`
	Name          string `json:"name"`
	Designation   string `json:"designation"`
	Subject       string `json:"subject"`
	Qualification string `json:"qualification"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	IsActive      bool   `json:"is_active"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

func teacherLogin(w http.ResponseWriter, r *http.Request) {
	var form struct {
		Identifier string `json:"identifier"`
		TeacherID  string `json:"teacher_id"`
		Username   string `json:"username"`
		Password   string `json:"password"`
	}
	if readJSON(r, &form) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	ident := strings.TrimSpace(form.Identifier)
	if ident == "" {
		ident = strings.TrimSpace(form.TeacherID)
	}
	if ident == "" {
		ident = strings.TrimSpace(form.Username)
	}
	if ident == "" || form.Password == "" {
		sendError(w, 400, "Teacher ID/email and password are required")
		return
	}

	var id, active int
	var code, name, pwHash string
	err := db.QueryRow(`SELECT id, COALESCE(teacher_code, ''), name, COALESCE(password_hash, ''), is_active
		FROM teachers WHERE UPPER(teacher_code) = UPPER(?) OR (email != '' AND LOWER(email) = LOWER(?))`,
		ident, ident).Scan(&id, &code, &name, &pwHash, &active)
	if err != nil || !checkBcrypt(form.Password, pwHash) {
		sendError(w, 401, "Wrong Teacher ID or password")
		return
	}
	if active == 0 {
		sendError(w, 403, "Your teacher account is deactivated. Please contact the school office.")
		return
	}

	tokenBytes := make([]byte, 32)
	rand.Read(tokenBytes)
	token := hex.EncodeToString(tokenBytes)
	if _, err := db.Exec("INSERT INTO teacher_sessions (token, teacher_id) VALUES (?, ?)", token, id); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: teacherCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 8 * 60 * 60,
	})
	sendJSON(w, 200, map[string]any{
		"id":           id,
		"teacher_code": code,
		"name":         name,
		"role":         "teacher",
	})
}

func teacherLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(teacherCookie); err == nil {
		db.Exec("DELETE FROM teacher_sessions WHERE token = ?", c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: teacherCookie, Value: "", Path: "/", MaxAge: -1})
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func loggedInTeacher(r *http.Request) (TeacherAccount, bool) {
	c, err := r.Cookie(teacherCookie)
	if err != nil {
		return TeacherAccount{}, false
	}
	var t TeacherAccount
	var active int
	err = db.QueryRow(`SELECT t.id, COALESCE(t.teacher_code, ''), t.name, t.designation, t.subject,
		t.qualification, t.email, COALESCE(t.phone, ''), t.is_active, COALESCE(t.created_at, ''), COALESCE(t.updated_at, '')
		FROM teachers t
		JOIN teacher_sessions s ON s.teacher_id = t.id
		WHERE s.token = ? AND s.created_at > datetime('now', '-8 hours')`, c.Value).
		Scan(&t.ID, &t.TeacherCode, &t.Name, &t.Designation, &t.Subject, &t.Qualification, &t.Email, &t.Phone, &active, &t.CreatedAt, &t.UpdatedAt)
	if err != nil || active == 0 {
		return TeacherAccount{}, false
	}
	t.IsActive = active == 1
	return t, true
}

func teacherOnly(next func(http.ResponseWriter, *http.Request, TeacherAccount)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t, ok := loggedInTeacher(r)
		if !ok {
			sendError(w, 401, "Please log in as a teacher first")
			return
		}
		next(w, r, t)
	}
}

func changeTeacherPassword(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	var form struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if readJSON(r, &form) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	var saved string
	if err := db.QueryRow("SELECT COALESCE(password_hash, '') FROM teachers WHERE id = ?", t.ID).Scan(&saved); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	if !checkBcrypt(form.Current, saved) {
		sendError(w, 400, "Your current password is not correct")
		return
	}
	if len(form.New) < 6 {
		sendError(w, 400, "The new password must have at least 6 characters")
		return
	}
	hash, err := hashBcrypt(form.New)
	if err != nil {
		sendError(w, 500, "Password hashing failed")
		return
	}
	if _, err := db.Exec("UPDATE teachers SET password_hash = ?, updated_at = datetime('now') WHERE id = ?", hash, t.ID); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]string{"message": "Password changed successfully"})
}
