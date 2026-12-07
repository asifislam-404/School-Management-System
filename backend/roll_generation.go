package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// studentWriteMu serializes transactional student roll generation and assignments
// so simultaneous admissions in SQLite never collide or produce duplicate rolls.
var studentWriteMu sync.Mutex

type sqlQueryable interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

type RollPreviewResponse struct {
	RollNumber        string `json:"roll_number"`
	ClassRoll         int    `json:"class_roll"`
	ClassCode         int    `json:"class_code"`
	SectionCode       int    `json:"section_code"`
	AcademicSessionID int    `json:"academic_session_id"`
	ClassID           int    `json:"class_id"`
	SectionID         int    `json:"section_id"`
}

func validateStudentPlacement(q sqlQueryable, sessionID, classID, sectionID, classCodeHint, secCodeHint int) (
	resolvedSesID, resolvedClassID, resolvedSecID, classCode, secCode int,
	className, secName, errMsg string,
) {
	resolvedSesID = sessionID
	if resolvedSesID <= 0 {
		resolvedSesID = activeSessionID()
	}
	var sesExists int
	if q.QueryRow("SELECT 1 FROM academic_sessions WHERE id = ?", resolvedSesID).Scan(&sesExists) != nil {
		return 0, 0, 0, 0, 0, "", "", "Invalid academic session"
	}

	if classID > 0 {
		if q.QueryRow("SELECT code, name FROM classes WHERE id = ?", classID).Scan(&classCode, &className) != nil {
			return 0, 0, 0, 0, 0, "", "", "Invalid class"
		}
		resolvedClassID = classID
	} else {
		if q.QueryRow("SELECT id, name FROM classes WHERE code = ?", classCodeHint).Scan(&resolvedClassID, &className) != nil {
			return 0, 0, 0, 0, 0, "", "", fmt.Sprintf("Class %d does not exist", classCodeHint)
		}
		classCode = classCodeHint
	}

	if sectionID > 0 {
		var secClassID int
		if q.QueryRow("SELECT class_id, code, name FROM sections WHERE id = ?", sectionID).Scan(&secClassID, &secCode, &secName) != nil {
			return 0, 0, 0, 0, 0, "", "", "Invalid section"
		}
		if secClassID != resolvedClassID {
			return 0, 0, 0, 0, 0, "", "", "Selected section does not belong to the selected class"
		}
		resolvedSecID = sectionID
	} else {
		if q.QueryRow("SELECT id, name FROM sections WHERE class_id = ? AND code = ?", resolvedClassID, secCodeHint).Scan(&resolvedSecID, &secName) != nil {
			return 0, 0, 0, 0, 0, "", "", fmt.Sprintf("Section %d does not exist in %s", secCodeHint, className)
		}
		secCode = secCodeHint
	}

	return resolvedSesID, resolvedClassID, resolvedSecID, classCode, secCode, className, secName, ""
}

// computeNextClassRoll returns the next available 1..99 serial roll for the given
// (academic_session_id, class_id, section_id) using both student_class_assignments and students.
func computeNextClassRoll(q sqlQueryable, sessionID, classID, sectionID, classCode, secCode int) (int, error) {
	used := map[int]bool{}
	maxCR := 0

	rows, err := q.Query(`
		SELECT class_roll FROM student_class_assignments
		WHERE academic_session_id = ? AND class_id = ? AND section_id = ?
		UNION
		SELECT class_roll FROM students
		WHERE academic_session_id = ? AND ((class_id = ? AND section_id = ?) OR (class = ? AND section = ?))`,
		sessionID, classID, sectionID,
		sessionID, classID, sectionID, classCode, secCode)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var cr int
		if rows.Scan(&cr) == nil && cr > 0 {
			used[cr] = true
			if cr > maxCR {
				maxCR = cr
			}
		}
	}

	// Prefer maxCR + 1 while within 1..99 and roll code isn't taken in this session.
	for cand := maxCR + 1; cand <= 99; cand++ {
		if !used[cand] && !rollExistsInSession(q, sessionID, rollCode(classCode, secCode, cand)) {
			return cand, nil
		}
	}
	// Fallback: check any gap 1..99 if section had deletions near 99.
	for cand := 1; cand <= 99; cand++ {
		if !used[cand] && !rollExistsInSession(q, sessionID, rollCode(classCode, secCode, cand)) {
			return cand, nil
		}
	}
	return 0, fmt.Errorf("maximum roll number limit (99) reached for this class and section")
}

func rollExistsInSession(q sqlQueryable, sessionID int, roll string) bool {
	var found int
	err := q.QueryRow("SELECT 1 FROM students WHERE academic_session_id = ? AND roll = ? LIMIT 1", sessionID, roll).Scan(&found)
	return err == nil && found == 1
}

// adminNextStudentRoll previews the next auto-generated six-digit roll number (CCSSRR).
// Note: This preview is informational only; addStudent recalculates inside a transaction.
func adminNextStudentRoll(w http.ResponseWriter, r *http.Request) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("academic_session_id"))
	if sesID <= 0 {
		sesID, _ = strconv.Atoi(r.URL.Query().Get("session_id"))
	}
	classID, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	sectionID, _ := strconv.Atoi(r.URL.Query().Get("section_id"))

	if sesID <= 0 || classID <= 0 || sectionID <= 0 {
		sendError(w, 400, "academic_session_id, class_id and section_id are required")
		return
	}

	rSesID, rClsID, rSecID, clsCode, secCode, _, _, errMsg := validateStudentPlacement(db, sesID, classID, sectionID, 0, 0)
	if errMsg != "" {
		sendError(w, 400, errMsg)
		return
	}

	nextRoll, err := computeNextClassRoll(db, rSesID, rClsID, rSecID, clsCode, secCode)
	if err != nil {
		sendError(w, 409, err.Error())
		return
	}

	sendJSON(w, 200, RollPreviewResponse{
		RollNumber:        rollCode(clsCode, secCode, nextRoll),
		ClassRoll:         nextRoll,
		ClassCode:         clsCode,
		SectionCode:       secCode,
		AcademicSessionID: rSesID,
		ClassID:           rClsID,
		SectionID:         rSecID,
	})
}

// adminCorrectStudentRoll performs an explicit, audited roll correction with admin password verification.
func adminCorrectStudentRoll(w http.ResponseWriter, r *http.Request) {
	old, err := findStudent(r.PathValue("roll"))
	if err != nil {
		sendError(w, 404, "Student not found")
		return
	}
	var f struct {
		NewClassRoll  int    `json:"new_class_roll"`
		Reason        string `json:"reason"`
		AdminPassword string `json:"admin_password"`
	}
	if readJSON(r, &f) != nil {
		sendError(w, 400, "Invalid request")
		return
	}
	f.Reason = strings.TrimSpace(f.Reason)
	if f.NewClassRoll < 1 || f.NewClassRoll > 99 {
		sendError(w, 400, "New class roll must be between 1 and 99")
		return
	}
	if len(f.Reason) < 5 {
		sendError(w, 400, "An explicit reason (at least 5 characters) is required for roll correction")
		return
	}
	var savedPw string
	db.QueryRow("SELECT value FROM settings WHERE key = 'admin_password'").Scan(&savedPw)
	if !checkPassword(f.AdminPassword, savedPw) {
		sendError(w, 403, "Admin authorization password is incorrect")
		return
	}

	newRoll := rollCode(old.Class, old.Section, f.NewClassRoll)
	if newRoll == old.Roll {
		sendError(w, 400, "New roll number is identical to the current roll number")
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

	var conflict int
	if tx.QueryRow(`SELECT COUNT(*) FROM students WHERE academic_session_id = ? AND roll = ? AND id != ?`,
		old.AcademicSessionID, newRoll, old.ID).Scan(&conflict) == nil && conflict > 0 {
		sendError(w, 409, "Roll "+newRoll+" is already assigned to another student in this session")
		return
	}

	if _, err := tx.Exec(`UPDATE students SET roll = ?, class_roll = ? WHERE id = ?`, newRoll, f.NewClassRoll, old.ID); err != nil {
		sendError(w, 409, "Failed to update student roll number")
		return
	}
	if _, err := tx.Exec(`UPDATE student_class_assignments SET class_roll = ?, updated_at = datetime('now')
		WHERE student_id = ? AND academic_session_id = ?`, f.NewClassRoll, old.ID, old.AcademicSessionID); err != nil {
		sendError(w, 409, "Failed to update student class assignment roll")
		return
	}

	insertAuditLogTx(tx, "ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "ROLL_CORRECTION", "student", old.ID,
		fmt.Sprintf("Changed roll from %s to %s; reason: %s", old.Roll, newRoll, f.Reason))

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}

	updated, err := findStudentByID(old.ID)
	if err == nil {
		sendJSON(w, 200, updated)
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "roll": newRoll, "class_roll": f.NewClassRoll})
}
