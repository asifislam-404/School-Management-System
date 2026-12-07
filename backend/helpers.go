package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"strings"
)

// ---------- JSON ----------

func sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func sendError(w http.ResponseWriter, status int, message string) {
	sendJSON(w, status, map[string]string{"error": message})
}

func readJSON(r *http.Request, into any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(into)
}

// ---------- Settings from .env ----------

// loadEnvFile reads KEY=VALUE lines from a .env file (if it exists).
func loadEnvFile(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && os.Getenv(strings.TrimSpace(key)) == "" {
			os.Setenv(strings.TrimSpace(key), strings.TrimSpace(value))
		}
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// ---------- Grades (Bangladesh grading system) ----------

// gradeFor turns marks out of 100 into a letter grade and grade point.
func gradeFor(marks int) (string, float64) {
	switch {
	case marks >= 80:
		return "A+", 5.0
	case marks >= 70:
		return "A", 4.0
	case marks >= 60:
		return "A-", 3.5
	case marks >= 50:
		return "B", 3.0
	case marks >= 40:
		return "C", 2.0
	case marks >= 33:
		return "D", 1.0
	default:
		return "F", 0.0
	}
}

// gradeForGPA gives the overall letter grade for a GPA.
func gradeForGPA(gpa float64) string {
	switch {
	case gpa >= 5:
		return "A+"
	case gpa >= 4:
		return "A"
	case gpa >= 3.5:
		return "A-"
	case gpa >= 3:
		return "B"
	case gpa >= 2:
		return "C"
	case gpa >= 1:
		return "D"
	default:
		return "F"
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// ---------- Audit Logging ----------

func insertAuditLogTx(tx *sql.Tx, actorRole string, actorID int, actorLabel, action, entityType string, entityID int, details string) {
	if tx == nil {
		return
	}
	tx.Exec(`INSERT INTO audit_logs (actor_role, actor_id, actor_label, action, entity_type, entity_id, details)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		actorRole, actorID, actorLabel, action, entityType, entityID, details)
}

func insertAuditLog(actorRole string, actorID int, actorLabel, action, entityType string, entityID int, details string) {
	if db == nil {
		return
	}
	db.Exec(`INSERT INTO audit_logs (actor_role, actor_id, actor_label, action, entity_type, entity_id, details)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		actorRole, actorID, actorLabel, action, entityType, entityID, details)
}
