package main

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
)

// Student portal login.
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
	err := db.QueryRow("SELECT id, name, password FROM students WHERE roll = ?", form.Roll).Scan(&id, &name, &saved)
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
	sendJSON(w, 200, map[string]string{"roll": form.Roll, "name": name})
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
	s, err := scanStudent(db.QueryRow(`SELECT `+studentColumns+` FROM students WHERE id = (
		SELECT student_id FROM student_sessions WHERE token = ? AND created_at > datetime('now', '-8 hours'))`, c.Value))
	return s, err == nil
}

// studentMe gives the logged-in student their own profile and marksheets.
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
	sendJSON(w, 200, map[string]any{"student": s, "results": results, "default_password": saved == ""})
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
