package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Admin authentication and shared password hashing helpers.

const sessionCookie = "tkni_session"

// Passwords are never saved as plain text: PBKDF2 "salt:hash" for legacy/admin/student.
func hashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, _ := pbkdf2.Key(sha256.New, password, salt, 100000, 32)
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(key)
}

func checkPassword(password, saved string) bool {
	if strings.HasPrefix(saved, "$2a$") || strings.HasPrefix(saved, "$2b$") || strings.HasPrefix(saved, "$2y$") {
		return checkBcrypt(password, saved)
	}
	saltHex, hashHex, ok := strings.Cut(saved, ":")
	salt, err := hex.DecodeString(saltHex)
	if !ok || err != nil {
		return false
	}
	key, _ := pbkdf2.Key(sha256.New, password, salt, 100000, 32)
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(key)), []byte(hashHex)) == 1
}

// hashBcrypt hashes a password securely with bcrypt.
func hashBcrypt(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// checkBcrypt verifies a plaintext password against a bcrypt hash.
func checkBcrypt(password, hash string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// ensureAdmin saves the admin password hash the first time the server runs.
func ensureAdmin() {
	var saved string
	if db.QueryRow("SELECT value FROM settings WHERE key = 'admin_password'").Scan(&saved) != nil {
		db.Exec("INSERT INTO settings (key, value) VALUES ('admin_password', ?)", hashPassword(getEnv("ADMIN_PASSWORD", "admin123")))
	}
}

func login(w http.ResponseWriter, r *http.Request) {
	var form struct{ Username, Password string }
	if readJSON(r, &form) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	var saved string
	db.QueryRow("SELECT value FROM settings WHERE key = 'admin_password'").Scan(&saved)
	if form.Username != getEnv("ADMIN_USERNAME", "admin") || !checkPassword(form.Password, saved) {
		sendError(w, 401, "Wrong username or password")
		return
	}

	tokenBytes := make([]byte, 32)
	rand.Read(tokenBytes)
	token := hex.EncodeToString(tokenBytes)
	db.Exec("INSERT INTO sessions (token) VALUES (?)", token)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 8 * 60 * 60, // 8 hours
	})
	sendJSON(w, 200, map[string]string{"username": form.Username, "role": "admin"})
}

func logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		db.Exec("DELETE FROM sessions WHERE token = ?", c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func isLoggedIn(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	var found int
	err = db.QueryRow("SELECT 1 FROM sessions WHERE token = ? AND created_at > datetime('now', '-8 hours')", c.Value).Scan(&found)
	return err == nil
}

func me(w http.ResponseWriter, r *http.Request) {
	if !isLoggedIn(r) {
		sendError(w, 401, "Not logged in")
		return
	}
	sendJSON(w, 200, map[string]string{"username": getEnv("ADMIN_USERNAME", "admin"), "role": "admin"})
}

// adminOnly wraps a handler so it only runs for a logged-in admin.
func adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLoggedIn(r) {
			sendError(w, 401, "Please log in first")
			return
		}
		next(w, r)
	}
}
