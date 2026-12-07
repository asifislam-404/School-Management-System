package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type AttendanceSessionDTO struct {
	ID                int    `json:"id"`
	SessionCode       string `json:"session_code"`
	TeacherID         int    `json:"teacher_id"`
	TeacherName       string `json:"teacher_name"`
	ClassID           int    `json:"class_id"`
	ClassName         string `json:"class_name"`
	SectionID         int    `json:"section_id"`
	SectionName       string `json:"section_name"`
	SubjectID         int    `json:"subject_id"`
	SubjectName       string `json:"subject_name"`
	SubjectCode       string `json:"subject_code,omitempty"`
	AcademicSessionID int    `json:"academic_session_id"`
	SessionName       string `json:"session_name"`
	AttendanceDate    string `json:"attendance_date"`
	DurationMinutes   int    `json:"duration_minutes"`
	StartTime         string `json:"start_time"`
	StartTimeISO      string `json:"start_time_iso,omitempty"`
	EndTime           string `json:"end_time"`
	ExpiresAt         string `json:"expires_at"`
	ExpiresAtISO      string `json:"expires_at_iso,omitempty"`
	RemainingSeconds  int    `json:"remaining_seconds"`
	ServerTime        string `json:"server_time,omitempty"`
	ServerTimeISO     string `json:"server_time_iso,omitempty"`
	Status            string `json:"status"`
	Finalized         bool   `json:"finalized"`
	FinalizedAt       string `json:"finalized_at,omitempty"`
	TotalStudents     int    `json:"total_students"`
	FaceVerifiedCount int    `json:"face_verified_count"`
	NotSubmittedCount int    `json:"not_submitted_count"`
	PresentCount      int    `json:"present_count"`
	AbsentCount       int    `json:"absent_count"`
	LateCount         int    `json:"late_count"`
	LeaveCount        int    `json:"leave_count"`
	PendingCount      int    `json:"pending_count"`
}

type LiveAttendanceStudentDTO struct {
	StudentID          int    `json:"student_id"`
	Roll               string `json:"roll"`
	ClassRoll          int    `json:"class_roll"`
	Name               string `json:"name"`
	Status             string `json:"status"` // Present, Absent, Late, Leave, or Pending
	VerificationMethod string `json:"verification_method"`
	VerifiedAt         string `json:"verified_at"`
	Remarks            string `json:"remarks"`
	FaceRegistered     bool   `json:"face_registered"`
}

func generateSessionCode() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "ATT-" + strings.ToUpper(hex.EncodeToString(b))
}

func defaultSessionDurationMinutes() int {
	if env := strings.TrimSpace(os.Getenv("BIOMETRIC_SESSION_TTL_MINUTES")); env != "" {
		if n, err := strconv.Atoi(env); err == nil && n >= 1 && n <= 20 {
			return n
		}
	}
	return 10
}

var sessionFinalizeMu sync.Mutex

// expireOverdueAttendanceSessions marks any past-expiry ACTIVE/PAUSED sessions as EXPIRED
// and transactionally finalizes all expired unfinalized sessions exactly once, marking any
// eligible non-submitting students in that class & section as Absent.
func expireOverdueAttendanceSessions() {
	if db == nil {
		return
	}
	sessionFinalizeMu.Lock()
	defer sessionFinalizeMu.Unlock()

	rows, err := db.Query(`SELECT id FROM attendance_sessions
		WHERE (status IN ('ACTIVE', 'PAUSED') AND expires_at != '' AND expires_at <= datetime('now'))
		   OR (status = 'EXPIRED' AND finalized = 0)`)
	if err != nil {
		return
	}
	var ids []int
	for rows.Next() {
		var id int
		if rows.Scan(&id) == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	rows.Close()

	for _, id := range ids {
		finalizeAttendanceSessionByID(id, "EXPIRED")
	}
}

// finalizeAttendanceSessionByID atomically finalizes a session inside a transaction:
// - Marks session as finalStatus ('EXPIRED' or 'STOPPED') and finalized = 1 (at most once)
// - Preserves all existing FACE/MANUAL attendance records (never overwrites teacher edits!)
// - Marks remaining eligible students in (academic_session_id, class_id, section_id) as Absent ('AUTO_EXPIRED').
func finalizeAttendanceSessionByID(sessionID int, finalStatus string) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var ses struct {
		sessionCode       string
		teacherID         int
		classID           int
		sectionID         int
		subjectID         sql.NullInt64
		academicSessionID int
		attendanceDate    string
		expiresAt         string
		status            string
		finalized         int
	}
	err = tx.QueryRow(`SELECT session_code, teacher_id, class_id, section_id, subject_id, academic_session_id, attendance_date, expires_at, status, finalized
		FROM attendance_sessions WHERE id = ?`, sessionID).
		Scan(&ses.sessionCode, &ses.teacherID, &ses.classID, &ses.sectionID, &ses.subjectID,
			&ses.academicSessionID, &ses.attendanceDate, &ses.expiresAt, &ses.status, &ses.finalized)
	if err != nil {
		return 0, err
	}
	if ses.finalized == 1 {
		return 0, nil
	}

	resClaim, err := tx.Exec(`UPDATE attendance_sessions
		SET status = ?,
		    end_time = CASE WHEN end_time = '' THEN COALESCE(NULLIF(expires_at, ''), datetime('now')) ELSE end_time END,
		    finalized = 1,
		    finalized_at = datetime('now'),
		    updated_at = datetime('now')
		WHERE id = ? AND finalized = 0`, finalStatus, sessionID)
	if err != nil {
		return 0, err
	}
	if claimed, _ := resClaim.RowsAffected(); claimed == 0 {
		return 0, nil
	}

	var subParam any = nil
	var resIns sql.Result
	if ses.subjectID.Valid && ses.subjectID.Int64 > 0 {
		subParam = int(ses.subjectID.Int64)
		resIns, err = tx.Exec(`INSERT OR IGNORE INTO attendance (
				student_id, class_id, section_id, teacher_id, subject_id, academic_session_id,
				attendance_session_id, attendance_date, status, verification_method, verified_at, remarks, taken_by_admin, created_at, updated_at
			)
			SELECT sca.student_id, ?, ?, ?, ?, ?,
			       ?, ?, 'Absent', 'AUTO_EXPIRED', COALESCE(NULLIF(?, ''), datetime('now')), 'Auto-marked absent after face attendance timer expired', 0, datetime('now'), datetime('now')
			FROM student_class_assignments sca
			JOIN student_subject_assignments ssa
			  ON ssa.student_id = sca.student_id
			 AND ssa.academic_session_id = sca.academic_session_id
			 AND ssa.class_id = sca.class_id
			 AND ssa.section_id = sca.section_id
			 AND ssa.subject_id = ?
			WHERE sca.academic_session_id = ? AND sca.class_id = ? AND sca.section_id = ?
			  AND NOT EXISTS (
				SELECT 1 FROM attendance a
				WHERE a.student_id = sca.student_id AND a.attendance_session_id = ?
			  )`,
			ses.classID, ses.sectionID, ses.teacherID, subParam, ses.academicSessionID,
			sessionID, ses.attendanceDate, ses.expiresAt,
			int(ses.subjectID.Int64),
			ses.academicSessionID, ses.classID, ses.sectionID,
			sessionID)
	} else {
		resIns, err = tx.Exec(`INSERT OR IGNORE INTO attendance (
				student_id, class_id, section_id, teacher_id, subject_id, academic_session_id,
				attendance_session_id, attendance_date, status, verification_method, verified_at, remarks, taken_by_admin, created_at, updated_at
			)
			SELECT sca.student_id, ?, ?, ?, NULL, ?,
			       ?, ?, 'Absent', 'AUTO_EXPIRED', COALESCE(NULLIF(?, ''), datetime('now')), 'Auto-marked absent after face attendance timer expired', 0, datetime('now'), datetime('now')
			FROM student_class_assignments sca
			WHERE sca.academic_session_id = ? AND sca.class_id = ? AND sca.section_id = ?
			  AND NOT EXISTS (
				SELECT 1 FROM attendance a
				WHERE a.student_id = sca.student_id AND a.attendance_session_id = ?
			  )`,
			ses.classID, ses.sectionID, ses.teacherID, ses.academicSessionID,
			sessionID, ses.attendanceDate, ses.expiresAt,
			ses.academicSessionID, ses.classID, ses.sectionID,
			sessionID)
	}
	if err != nil {
		return 0, err
	}
	absentMarked, _ := resIns.RowsAffected()

	insertAuditLogTx(tx, "SYSTEM", 0, "timer-finalizer", "ATTENDANCE_SESSION_FINALIZED", "attendance_session", sessionID,
		fmt.Sprintf("Finalized session %s (%s): auto-marked %d non-submitting student(s) Absent", ses.sessionCode, finalStatus, absentMarked))

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return absentMarked, nil
}

func sqliteToRFC3339(ts string) string {
	ts = strings.TrimSpace(ts)
	if ts == "" {
		return ""
	}
	parsed, err := time.Parse("2006-01-02 15:04:05", ts)
	if err != nil {
		return ""
	}
	return parsed.UTC().Format(time.RFC3339)
}

func computeRemainingSeconds(expiresAt, status string) int {
	if (status != "ACTIVE" && status != "PAUSED") || strings.TrimSpace(expiresAt) == "" {
		return 0
	}
	exp, err := time.Parse("2006-01-02 15:04:05", expiresAt)
	if err != nil {
		return 0
	}
	rem := int(math.Ceil(time.Until(exp.UTC()).Seconds()))
	if rem < 0 {
		return 0
	}
	return rem
}

func loadAttendanceSessionDTO(sessionID int) (AttendanceSessionDTO, error) {
	expireOverdueAttendanceSessions()
	var dto AttendanceSessionDTO
	var fin int
	err := db.QueryRow(`SELECT ats.id, ats.session_code, ats.teacher_id, COALESCE(t.name, '-'),
		ats.class_id, c.name, ats.section_id, sec.name,
		COALESCE(ats.subject_id, 0), COALESCE(sub.name, 'Daily Section Attendance'), COALESCE(sub.code, ''),
		ats.academic_session_id, ses.name, ats.attendance_date, COALESCE(ats.duration_minutes, 10),
		ats.start_time, ats.end_time, ats.expires_at, ats.status, COALESCE(ats.finalized, 0), COALESCE(ats.finalized_at, '')
		FROM attendance_sessions ats
		JOIN classes c ON c.id = ats.class_id
		JOIN sections sec ON sec.id = ats.section_id
		JOIN academic_sessions ses ON ses.id = ats.academic_session_id
		LEFT JOIN teachers t ON t.id = ats.teacher_id
		LEFT JOIN subjects sub ON sub.id = ats.subject_id
		WHERE ats.id = ?`, sessionID).
		Scan(&dto.ID, &dto.SessionCode, &dto.TeacherID, &dto.TeacherName,
			&dto.ClassID, &dto.ClassName, &dto.SectionID, &dto.SectionName,
			&dto.SubjectID, &dto.SubjectName, &dto.SubjectCode, &dto.AcademicSessionID, &dto.SessionName,
			&dto.AttendanceDate, &dto.DurationMinutes, &dto.StartTime, &dto.EndTime, &dto.ExpiresAt, &dto.Status, &fin, &dto.FinalizedAt)
	if err == nil {
		dto.Finalized = fin == 1
		dto.RemainingSeconds = computeRemainingSeconds(dto.ExpiresAt, dto.Status)
		nowUTC := time.Now().UTC()
		dto.ServerTime = nowUTC.Format("2006-01-02 15:04:05")
		dto.ServerTimeISO = nowUTC.Format(time.RFC3339)
		dto.StartTimeISO = sqliteToRFC3339(dto.StartTime)
		dto.ExpiresAtISO = sqliteToRFC3339(dto.ExpiresAt)
	}
	return dto, err
}

func loadAttendanceSessionDTOWithCounts(sessionID int) (AttendanceSessionDTO, error) {
	dto, err := loadAttendanceSessionDTO(sessionID)
	if err != nil {
		return dto, err
	}
	if dto.SubjectID > 0 {
		db.QueryRow(`SELECT COUNT(*) FROM student_subject_assignments ssa
			JOIN student_class_assignments sca ON sca.student_id = ssa.student_id
				AND sca.academic_session_id = ssa.academic_session_id
				AND sca.class_id = ssa.class_id AND sca.section_id = ssa.section_id
			WHERE ssa.academic_session_id = ? AND ssa.class_id = ? AND ssa.section_id = ? AND ssa.subject_id = ?`,
			dto.AcademicSessionID, dto.ClassID, dto.SectionID, dto.SubjectID).Scan(&dto.TotalStudents)
	} else {
		db.QueryRow(`SELECT COUNT(*) FROM student_class_assignments
			WHERE academic_session_id = ? AND class_id = ? AND section_id = ?`,
			dto.AcademicSessionID, dto.ClassID, dto.SectionID).Scan(&dto.TotalStudents)
	}
	db.QueryRow(`SELECT
		COALESCE(SUM(CASE WHEN status = 'Present' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'Present' AND verification_method IN ('FACE', 'FACE_RECOGNITION') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'Absent' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'Late' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'Leave' THEN 1 ELSE 0 END), 0)
		FROM attendance WHERE attendance_session_id = ?`, dto.ID).
		Scan(&dto.PresentCount, &dto.FaceVerifiedCount, &dto.AbsentCount, &dto.LateCount, &dto.LeaveCount)
	marked := dto.PresentCount + dto.AbsentCount + dto.LateCount + dto.LeaveCount
	dto.PendingCount = max(0, dto.TotalStudents-marked)
	dto.NotSubmittedCount = max(0, dto.TotalStudents-dto.FaceVerifiedCount)
	return dto, nil
}

func buildLiveSessionPayload(dto AttendanceSessionDTO) (map[string]any, error) {
	subEnrollJoin := ""
	args := []any{}
	if dto.SubjectID > 0 {
		subEnrollJoin = `JOIN student_subject_assignments ssa
			ON ssa.student_id = sca.student_id
			AND ssa.academic_session_id = sca.academic_session_id
			AND ssa.class_id = sca.class_id
			AND ssa.section_id = sca.section_id
			AND ssa.subject_id = ? `
		args = append(args, dto.SubjectID)
	}
	args = append(args, dto.ID, dto.AcademicSessionID, dto.ClassID, dto.SectionID)

	rows, err := db.Query(`SELECT st.id, st.roll, sca.class_roll, st.name,
		COALESCE(a.status, 'Pending'), COALESCE(a.verification_method, ''), COALESCE(a.verified_at, ''), COALESCE(a.remarks, ''),
		CASE WHEN sfp.id IS NOT NULL AND sfp.encrypted_face_template != '' AND sfp.is_active = 1 AND sfp.consent_status = 'GRANTED' THEN 1 ELSE 0 END
		FROM student_class_assignments sca
		`+subEnrollJoin+`
		JOIN students st ON st.id = sca.student_id
		LEFT JOIN attendance a ON a.attendance_session_id = ? AND a.student_id = sca.student_id
		LEFT JOIN student_face_profiles sfp ON sfp.student_id = st.id
		WHERE sca.academic_session_id = ? AND sca.class_id = ? AND sca.section_id = ?
		ORDER BY sca.class_roll`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	students := []LiveAttendanceStudentDTO{}
	dto.TotalStudents = 0
	dto.FaceVerifiedCount = 0
	dto.NotSubmittedCount = 0
	dto.PresentCount = 0
	dto.AbsentCount = 0
	dto.LateCount = 0
	dto.LeaveCount = 0
	dto.PendingCount = 0

	for rows.Next() {
		var row LiveAttendanceStudentDTO
		var faceReg int
		rows.Scan(&row.StudentID, &row.Roll, &row.ClassRoll, &row.Name,
			&row.Status, &row.VerificationMethod, &row.VerifiedAt, &row.Remarks, &faceReg)
		row.FaceRegistered = faceReg == 1
		students = append(students, row)
		dto.TotalStudents++
		switch row.Status {
		case "Present":
			dto.PresentCount++
			if row.VerificationMethod == "FACE" || row.VerificationMethod == "FACE_RECOGNITION" {
				dto.FaceVerifiedCount++
			}
		case "Absent":
			dto.AbsentCount++
			if row.VerificationMethod == "AUTO_EXPIRED" {
				dto.NotSubmittedCount++
			}
		case "Late":
			dto.LateCount++
		case "Leave":
			dto.LeaveCount++
		default:
			dto.PendingCount++
			dto.NotSubmittedCount++
		}
	}

	return map[string]any{
		"session":           dto,
		"students":          students,
		"biometric_enabled": settingEnabled("biometric_attendance_enabled", "1"),
	}, nil
}

// ===================== Teacher Attendance Session Controls =====================

func teacherStartAttendanceSession(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	var f struct {
		AcademicSessionID int    `json:"academic_session_id"`
		ClassID           int    `json:"class_id"`
		SectionID         int    `json:"section_id"`
		SubjectID         int    `json:"subject_id"`
		AttendanceDate    string `json:"attendance_date"`
		DurationMinutes   int    `json:"duration_minutes"`
	}
	if readJSON(r, &f) != nil || f.ClassID <= 0 || f.SectionID <= 0 || f.SubjectID <= 0 {
		sendError(w, 400, "class_id, section_id and subject_id (course) are required")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = activeSessionID()
	}
	f.AttendanceDate = strings.TrimSpace(f.AttendanceDate)
	if f.AttendanceDate == "" {
		f.AttendanceDate = time.Now().Format("2006-01-02")
	}
	if f.DurationMinutes == 0 {
		f.DurationMinutes = defaultSessionDurationMinutes()
	}
	if f.DurationMinutes < 1 || f.DurationMinutes > 20 {
		sendError(w, 400, "Duration must be between 1 and 20 minutes")
		return
	}

	// Enforce strict teacher class/section/course assignment
	if !teacherHasSubjectAccess(t.ID, f.ClassID, f.SectionID, f.SubjectID, f.AcademicSessionID) {
		sendError(w, 403, "You are not assigned to this course in this class and section")
		return
	}

	expireOverdueAttendanceSessions()

	var activeExisting int
	db.QueryRow(`SELECT COUNT(*) FROM attendance_sessions
		WHERE teacher_id = ? AND academic_session_id = ? AND class_id = ? AND section_id = ? AND subject_id = ?
		AND attendance_date = ? AND status IN ('ACTIVE', 'PAUSED')`,
		t.ID, f.AcademicSessionID, f.ClassID, f.SectionID, f.SubjectID, f.AttendanceDate).Scan(&activeExisting)
	if activeExisting > 0 {
		sendError(w, 409, "An attendance session is already active or paused for this teacher, course and date")
		return
	}

	var subParam any = f.SubjectID
	code := generateSessionCode()
	expiresAt := time.Now().UTC().Add(time.Duration(f.DurationMinutes) * time.Minute).Format("2006-01-02 15:04:05")

	res, err := db.Exec(`INSERT INTO attendance_sessions
		(session_code, teacher_id, class_id, section_id, subject_id, academic_session_id, attendance_date, duration_minutes, start_time, expires_at, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), ?, 'ACTIVE')`,
		code, t.ID, f.ClassID, f.SectionID, subParam, f.AcademicSessionID, f.AttendanceDate, f.DurationMinutes, expiresAt)
	if err != nil {
		sendError(w, 500, "Failed to start attendance session")
		return
	}
	id, _ := res.LastInsertId()
	insertAuditLog("TEACHER", t.ID, t.TeacherCode, "ATTENDANCE_SESSION_STARTED", "attendance_session", int(id),
		fmt.Sprintf("Started session %s (class_id=%d, section_id=%d, subject_id=%d, date=%s)", code, f.ClassID, f.SectionID, f.SubjectID, f.AttendanceDate))

	dto, err := loadAttendanceSessionDTO(int(id))
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	payload, err := buildLiveSessionPayload(dto)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 201, payload)
}

func teacherListAttendanceSessions(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	expireOverdueAttendanceSessions()
	where := []string{"ats.teacher_id = ?"}
	args := []any{t.ID}
	if sesID, err := strconv.Atoi(r.URL.Query().Get("session_id")); err == nil && sesID > 0 {
		where, args = append(where, "ats.academic_session_id = ?"), append(args, sesID)
	}
	if cid, err := strconv.Atoi(r.URL.Query().Get("class_id")); err == nil && cid > 0 {
		where, args = append(where, "ats.class_id = ?"), append(args, cid)
	}
	if sid, err := strconv.Atoi(r.URL.Query().Get("section_id")); err == nil && sid > 0 {
		where, args = append(where, "ats.section_id = ?"), append(args, sid)
	}
	if subID, err := strconv.Atoi(r.URL.Query().Get("subject_id")); err == nil && subID > 0 {
		where, args = append(where, "ats.subject_id = ?"), append(args, subID)
	}
	if status := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status"))); status != "" {
		where, args = append(where, "ats.status = ?"), append(args, status)
	}

	rows, err := db.Query(`SELECT ats.id, ats.session_code, ats.teacher_id, t.name,
		ats.class_id, c.name, ats.section_id, sec.name,
		COALESCE(ats.subject_id, 0), COALESCE(sub.name, 'Daily Section Attendance'),
		ats.academic_session_id, ses.name, ats.attendance_date, COALESCE(ats.duration_minutes, 10),
		ats.start_time, ats.end_time, ats.expires_at, ats.status, COALESCE(ats.finalized, 0), COALESCE(ats.finalized_at, ''),
		CASE WHEN ats.subject_id IS NOT NULL THEN
			(SELECT COUNT(*) FROM student_subject_assignments ssa
				JOIN student_class_assignments sca ON sca.student_id = ssa.student_id
					AND sca.academic_session_id = ssa.academic_session_id
					AND sca.class_id = ssa.class_id AND sca.section_id = ssa.section_id
				WHERE ssa.academic_session_id = ats.academic_session_id AND ssa.class_id = ats.class_id AND ssa.section_id = ats.section_id AND ssa.subject_id = ats.subject_id)
		ELSE
			(SELECT COUNT(*) FROM student_class_assignments sca WHERE sca.academic_session_id = ats.academic_session_id AND sca.class_id = ats.class_id AND sca.section_id = ats.section_id)
		END,
		(SELECT COUNT(*) FROM attendance a WHERE a.attendance_session_id = ats.id AND a.status = 'Present'),
		(SELECT COUNT(*) FROM attendance a WHERE a.attendance_session_id = ats.id AND a.status = 'Present' AND a.verification_method IN ('FACE', 'FACE_RECOGNITION')),
		(SELECT COUNT(*) FROM attendance a WHERE a.attendance_session_id = ats.id AND a.status = 'Absent'),
		(SELECT COUNT(*) FROM attendance a WHERE a.attendance_session_id = ats.id AND a.status = 'Late'),
		(SELECT COUNT(*) FROM attendance a WHERE a.attendance_session_id = ats.id AND a.status = 'Leave')
		FROM attendance_sessions ats
		JOIN teachers t ON t.id = ats.teacher_id
		JOIN classes c ON c.id = ats.class_id
		JOIN sections sec ON sec.id = ats.section_id
		JOIN academic_sessions ses ON ses.id = ats.academic_session_id
		LEFT JOIN subjects sub ON sub.id = ats.subject_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY ats.id DESC LIMIT 50`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()

	list := []AttendanceSessionDTO{}
	for rows.Next() {
		var dto AttendanceSessionDTO
		var fin int
		rows.Scan(&dto.ID, &dto.SessionCode, &dto.TeacherID, &dto.TeacherName,
			&dto.ClassID, &dto.ClassName, &dto.SectionID, &dto.SectionName,
			&dto.SubjectID, &dto.SubjectName, &dto.AcademicSessionID, &dto.SessionName,
			&dto.AttendanceDate, &dto.DurationMinutes, &dto.StartTime, &dto.EndTime, &dto.ExpiresAt, &dto.Status, &fin, &dto.FinalizedAt,
			&dto.TotalStudents, &dto.PresentCount, &dto.FaceVerifiedCount, &dto.AbsentCount, &dto.LateCount, &dto.LeaveCount)
		dto.Finalized = fin == 1
		dto.RemainingSeconds = computeRemainingSeconds(dto.ExpiresAt, dto.Status)
		marked := dto.PresentCount + dto.AbsentCount + dto.LateCount + dto.LeaveCount
		dto.PendingCount = max(0, dto.TotalStudents-marked)
		dto.NotSubmittedCount = dto.TotalStudents - dto.FaceVerifiedCount
		list = append(list, dto)
	}
	sendJSON(w, 200, list)
}

func teacherChangeAttendanceSessionState(w http.ResponseWriter, r *http.Request, t TeacherAccount, targetAction string) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid attendance session ID")
		return
	}
	dto, err := loadAttendanceSessionDTO(id)
	if err != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}
	if dto.TeacherID != t.ID || !teacherHasSectionAccess(t.ID, dto.ClassID, dto.SectionID, dto.AcademicSessionID) {
		sendError(w, 403, "You are not authorized to manage this attendance session")
		return
	}

	var newStatus, auditAction string
	switch targetAction {
	case "PAUSE":
		if dto.Status != "ACTIVE" {
			sendError(w, 409, "Only an ACTIVE session can be paused")
			return
		}
		newStatus, auditAction = "PAUSED", "ATTENDANCE_SESSION_PAUSED"
		db.Exec("UPDATE attendance_sessions SET status = ?, updated_at = datetime('now') WHERE id = ?", newStatus, id)
	case "RESUME":
		if dto.Status != "PAUSED" {
			sendError(w, 409, "Only a PAUSED session can be resumed")
			return
		}
		newStatus, auditAction = "ACTIVE", "ATTENDANCE_SESSION_RESUMED"
		db.Exec("UPDATE attendance_sessions SET status = ?, updated_at = datetime('now') WHERE id = ?", newStatus, id)
	case "STOP":
		if dto.Status != "ACTIVE" && dto.Status != "PAUSED" {
			sendError(w, 409, "Session is already stopped or expired")
			return
		}
		newStatus, auditAction = "STOPPED", "ATTENDANCE_SESSION_STOPPED"
		db.Exec("UPDATE attendance_sessions SET status = ?, end_time = datetime('now'), updated_at = datetime('now') WHERE id = ?", newStatus, id)
	}

	insertAuditLog("TEACHER", t.ID, t.TeacherCode, auditAction, "attendance_session", id,
		fmt.Sprintf("Session %s changed from %s to %s", dto.SessionCode, dto.Status, newStatus))

	updated, _ := loadAttendanceSessionDTO(id)
	payload, err := buildLiveSessionPayload(updated)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, payload)
}

func teacherPauseAttendanceSession(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	teacherChangeAttendanceSessionState(w, r, t, "PAUSE")
}

func teacherResumeAttendanceSession(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	teacherChangeAttendanceSessionState(w, r, t, "RESUME")
}

func teacherStopAttendanceSession(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	teacherChangeAttendanceSessionState(w, r, t, "STOP")
}

func teacherStopAttendanceSessionByBody(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	if id <= 0 {
		var f struct {
			SessionID           int `json:"session_id"`
			AttendanceSessionID int `json:"attendance_session_id"`
			ID                  int `json:"id"`
		}
		if readJSON(r, &f) == nil {
			if f.SessionID > 0 {
				id = f.SessionID
			} else if f.AttendanceSessionID > 0 {
				id = f.AttendanceSessionID
			} else {
				id = f.ID
			}
		}
	}
	if id <= 0 {
		sendError(w, 400, "session_id is required")
		return
	}
	r.SetPathValue("id", strconv.Itoa(id))
	teacherChangeAttendanceSessionState(w, r, t, "STOP")
}

func teacherFinalizeAttendanceSession(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid attendance session ID")
		return
	}
	dto, err := loadAttendanceSessionDTO(id)
	if err != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}
	if dto.TeacherID != t.ID || !teacherHasSectionAccess(t.ID, dto.ClassID, dto.SectionID, dto.AcademicSessionID) {
		sendError(w, 403, "You are not authorized to finalize this attendance session")
		return
	}
	finalStatus := dto.Status
	if finalStatus == "ACTIVE" || finalStatus == "PAUSED" {
		finalStatus = "STOPPED"
	}
	if _, err := finalizeAttendanceSessionByID(id, finalStatus); err != nil {
		sendError(w, 500, "Failed to finalize attendance session")
		return
	}
	updated, _ := loadAttendanceSessionDTO(id)
	payload, err := buildLiveSessionPayload(updated)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, payload)
}

func teacherGetLiveAttendanceSession(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid attendance session ID")
		return
	}
	dto, err := loadAttendanceSessionDTO(id)
	if err != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}
	if dto.TeacherID != t.ID {
		sendError(w, 403, "You are not authorized to view another teacher's attendance session")
		return
	}
	if dto.SubjectID > 0 && !teacherHasSubjectAccess(t.ID, dto.ClassID, dto.SectionID, dto.SubjectID, dto.AcademicSessionID) {
		sendError(w, 403, "You are not assigned to this course")
		return
	}
	payload, err := buildLiveSessionPayload(dto)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, payload)
}

func teacherManualVerifyInSession(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid attendance session ID")
		return
	}
	dto, err := loadAttendanceSessionDTO(id)
	if err != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}
	if dto.TeacherID != t.ID || (dto.SubjectID > 0 && !teacherHasSubjectAccess(t.ID, dto.ClassID, dto.SectionID, dto.SubjectID, dto.AcademicSessionID)) || (dto.SubjectID == 0 && !teacherHasSectionAccess(t.ID, dto.ClassID, dto.SectionID, dto.AcademicSessionID)) {
		sendError(w, 403, "You are not authorized to verify attendance for this session")
		return
	}

	var f struct {
		StudentID int    `json:"student_id"`
		Status    string `json:"status"`
		Remarks   string `json:"remarks"`
	}
	if readJSON(r, &f) != nil || f.StudentID <= 0 {
		sendError(w, 400, "student_id is required")
		return
	}
	if strings.TrimSpace(f.Status) == "" {
		f.Status = "Present"
	}
	if !validAttendanceStatus(f.Status) {
		sendError(w, 400, "Status must be Present, Absent, Late, or Leave")
		return
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	var enrolled int
	if dto.SubjectID > 0 {
		if tx.QueryRow(`SELECT COUNT(*) FROM student_class_assignments sca
			JOIN student_subject_assignments ssa
			  ON ssa.student_id = sca.student_id AND ssa.academic_session_id = sca.academic_session_id
			 AND ssa.class_id = sca.class_id AND ssa.section_id = sca.section_id
			WHERE sca.student_id = ? AND sca.class_id = ? AND sca.section_id = ? AND sca.academic_session_id = ?
			  AND ssa.subject_id = ?`,
			f.StudentID, dto.ClassID, dto.SectionID, dto.AcademicSessionID, dto.SubjectID).Scan(&enrolled) != nil || enrolled == 0 {
			sendError(w, 403, "Student is not enrolled in this course and section")
			return
		}
	} else {
		if tx.QueryRow(`SELECT COUNT(*) FROM student_class_assignments
			WHERE student_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?`,
			f.StudentID, dto.ClassID, dto.SectionID, dto.AcademicSessionID).Scan(&enrolled) != nil || enrolled == 0 {
			sendError(w, 403, "Student is not enrolled in this class and section")
			return
		}
	}

	var subParam any = nil
	if dto.SubjectID > 0 {
		subParam = dto.SubjectID
	}

	var existingID int
	var existingStatus, existingMethod string
	err = tx.QueryRow(`SELECT id, status, verification_method FROM attendance
		WHERE student_id = ? AND attendance_session_id = ?`,
		f.StudentID, dto.ID).Scan(&existingID, &existingStatus, &existingMethod)
	if err == nil && existingID > 0 {
		if !settingEnabled("teacher_can_edit_attendance", "1") && existingStatus != "" {
			sendError(w, 403, "Attendance for this student has already been recorded and editing requires Admin permission")
			return
		}
		if _, err := tx.Exec(`UPDATE attendance SET status = ?, remarks = ?, verification_method = 'MANUAL',
			attendance_session_id = ?, teacher_id = ?, modified_by = ?, verified_at = datetime('now'), updated_at = datetime('now') WHERE id = ?`,
			f.Status, strings.TrimSpace(f.Remarks), dto.ID, t.ID, t.ID, existingID); err != nil {
			sendError(w, 500, "Failed to update attendance")
			return
		}
		tx.Exec(`INSERT INTO attendance_edit_history (
				attendance_id, student_id, attendance_session_id, teacher_id, edited_by_role, edited_by_label,
				previous_status, new_status, previous_method, new_method, remarks
			) VALUES (?, ?, ?, ?, 'TEACHER', ?, ?, ?, ?, 'MANUAL', ?)`,
			existingID, f.StudentID, dto.ID, t.ID, t.TeacherCode, existingStatus, f.Status, existingMethod, strings.TrimSpace(f.Remarks))
	} else {
		if _, err := tx.Exec(`INSERT INTO attendance (
				student_id, class_id, section_id, teacher_id, subject_id, academic_session_id,
				attendance_session_id, attendance_date, status, verification_method, verified_at, modified_by, remarks, taken_by_admin, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'MANUAL', datetime('now'), ?, ?, 0, datetime('now'), datetime('now'))`,
			f.StudentID, dto.ClassID, dto.SectionID, t.ID, subParam, dto.AcademicSessionID,
			dto.ID, dto.AttendanceDate, f.Status, t.ID, strings.TrimSpace(f.Remarks)); err != nil {
			sendError(w, 409, "Attendance already recorded for this student")
			return
		}
	}

	insertAuditLogTx(tx, "TEACHER", t.ID, t.TeacherCode, "MANUAL_ATTENDANCE_VERIFIED", "attendance_session", dto.ID,
		fmt.Sprintf("Manually verified student_id=%d as %s in session %s", f.StudentID, f.Status, dto.SessionCode))

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}

	updated, _ := loadAttendanceSessionDTO(dto.ID)
	payload, err := buildLiveSessionPayload(updated)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, payload)
}

// ===================== Student Active Session & Face Verification =====================

// studentCurrentEnrollment finds the student's authoritative class/section/session assignment.
func studentCurrentEnrollment(s Student) (sessionID, classID, sectionID int) {
	err := db.QueryRow(`SELECT academic_session_id, class_id, section_id
		FROM student_class_assignments
		WHERE student_id = ?
		ORDER BY is_current DESC, id DESC LIMIT 1`, s.ID).
		Scan(&sessionID, &classID, &sectionID)
	if err == nil && sessionID > 0 && classID > 0 && sectionID > 0 {
		return sessionID, classID, sectionID
	}
	return s.AcademicSessionID, s.ClassID, s.SectionID
}

type StudentCourseAttendanceSummary struct {
	TotalClasses         int     `json:"total_classes"`
	TotalPresent         int     `json:"total_present"`
	TotalAbsent          int     `json:"total_absent"`
	TotalLate            int     `json:"total_late"`
	TotalLeave           int     `json:"total_leave"`
	AttendancePercentage float64 `json:"attendance_percentage"`
}

type StudentCourseDTO struct {
	SubjectID               int                            `json:"subject_id"`
	CourseID                int                            `json:"course_id"`
	SubjectName             string                         `json:"subject_name"`
	SubjectCode             string                         `json:"subject_code"`
	ClassID                 int                            `json:"class_id"`
	ClassName               string                         `json:"class_name"`
	SectionID               int                            `json:"section_id"`
	SectionName             string                         `json:"section_name"`
	AcademicSessionID       int                            `json:"academic_session_id"`
	SessionName             string                         `json:"session_name"`
	TeacherID               int                            `json:"teacher_id"`
	TeacherName             string                         `json:"teacher_name"`
	TeacherCode             string                         `json:"teacher_code"`
	FaceAttendanceStatus    string                         `json:"face_attendance_status"` // ACTIVE, PAUSED, EXPIRED, CLOSED, INACTIVE
	Active                  bool                           `json:"active"`
	Expired                 bool                           `json:"expired"`
	Closed                  bool                           `json:"closed"`
	RemainingSeconds        int                            `json:"remaining_seconds"`
	AlreadySubmitted        bool                           `json:"already_submitted"`
	StudentAttendanceStatus string                         `json:"student_attendance_status"`
	VerificationMethod      string                         `json:"verification_method"`
	Session                 *AttendanceSessionDTO          `json:"session"`
	Summary                 StudentCourseAttendanceSummary `json:"summary"`
}

func loadStudentCoursesData(s Student) []StudentCourseDTO {
	expireOverdueAttendanceSessions()
	sesID, clsID, secID := studentCurrentEnrollment(s)

	rows, err := db.Query(`SELECT ssa.subject_id, sub.name, sub.code,
		ssa.class_id, c.name, ssa.section_id, sec.name,
		ssa.academic_session_id, ses.name,
		COALESCE(ssa.teacher_id, tsa.teacher_id, 0),
		COALESCE(t.name, ''), COALESCE(t.teacher_code, '')
		FROM student_subject_assignments ssa
		JOIN subjects sub ON sub.id = ssa.subject_id
		JOIN classes c ON c.id = ssa.class_id
		JOIN sections sec ON sec.id = ssa.section_id
		JOIN academic_sessions ses ON ses.id = ssa.academic_session_id
		LEFT JOIN teacher_subject_assignments tsa
		  ON ssa.teacher_id IS NULL
		 AND tsa.academic_session_id = ssa.academic_session_id
		 AND tsa.class_id = ssa.class_id
		 AND tsa.section_id = ssa.section_id
		 AND tsa.subject_id = ssa.subject_id
		LEFT JOIN teachers t ON t.id = COALESCE(ssa.teacher_id, tsa.teacher_id)
		WHERE ssa.student_id = ? AND ssa.academic_session_id = ? AND ssa.class_id = ? AND ssa.section_id = ?
		ORDER BY sub.name, t.name`, s.ID, sesID, clsID, secID)
	if err != nil {
		return []StudentCourseDTO{}
	}
	defer rows.Close()

	list := []StudentCourseDTO{}
	for rows.Next() {
		var c StudentCourseDTO
		rows.Scan(&c.SubjectID, &c.SubjectName, &c.SubjectCode,
			&c.ClassID, &c.ClassName, &c.SectionID, &c.SectionName,
			&c.AcademicSessionID, &c.SessionName,
			&c.TeacherID, &c.TeacherName, &c.TeacherCode)
		c.CourseID = c.SubjectID
		c.FaceAttendanceStatus = "INACTIVE"
		list = append(list, c)
	}
	rows.Close()

	for i := range list {
		c := &list[i]

		// Per-course historical attendance summary for this student
		sumWhere := "student_id = ? AND academic_session_id = ? AND subject_id = ?"
		sumArgs := []any{s.ID, c.AcademicSessionID, c.SubjectID}
		if c.TeacherID > 0 {
			sumWhere += " AND (teacher_id = ? OR teacher_id IS NULL OR taken_by_admin = 1)"
			sumArgs = append(sumArgs, c.TeacherID)
		}
		db.QueryRow(`SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'Present' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'Absent' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'Late' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'Leave' THEN 1 ELSE 0 END), 0)
			FROM attendance WHERE `+sumWhere, sumArgs...).
			Scan(&c.Summary.TotalClasses, &c.Summary.TotalPresent, &c.Summary.TotalAbsent, &c.Summary.TotalLate, &c.Summary.TotalLeave)
		if c.Summary.TotalClasses > 0 {
			c.Summary.AttendancePercentage = round2(float64(c.Summary.TotalPresent) * 100 / float64(c.Summary.TotalClasses))
		}

		// Look up active/paused session specifically for this course (and teacher, if assigned)
		var activeID int
		if c.TeacherID > 0 {
			db.QueryRow(`SELECT id FROM attendance_sessions
				WHERE teacher_id = ? AND academic_session_id = ? AND class_id = ? AND section_id = ? AND subject_id = ?
				  AND status IN ('ACTIVE', 'PAUSED')
				  AND (expires_at = '' OR expires_at > datetime('now'))
				ORDER BY CASE WHEN status = 'ACTIVE' THEN 0 ELSE 1 END, id DESC LIMIT 1`,
				c.TeacherID, c.AcademicSessionID, c.ClassID, c.SectionID, c.SubjectID).Scan(&activeID)
		} else {
			db.QueryRow(`SELECT id FROM attendance_sessions
				WHERE academic_session_id = ? AND class_id = ? AND section_id = ? AND subject_id = ?
				  AND status IN ('ACTIVE', 'PAUSED')
				  AND (expires_at = '' OR expires_at > datetime('now'))
				ORDER BY CASE WHEN status = 'ACTIVE' THEN 0 ELSE 1 END, id DESC LIMIT 1`,
				c.AcademicSessionID, c.ClassID, c.SectionID, c.SubjectID).Scan(&activeID)
		}

		if activeID > 0 {
			if dto, err := loadAttendanceSessionDTO(activeID); err == nil {
				if c.TeacherID == 0 && dto.TeacherID > 0 {
					c.TeacherID = dto.TeacherID
					c.TeacherName = dto.TeacherName
				}
				c.Session = &dto
				c.FaceAttendanceStatus = dto.Status
				c.Active = dto.Status == "ACTIVE"
				c.RemainingSeconds = dto.RemainingSeconds
				var stuStatus, stuMethod string
				_ = db.QueryRow(`SELECT status, COALESCE(verification_method, '') FROM attendance
					WHERE student_id = ? AND attendance_session_id = ? LIMIT 1`,
					s.ID, dto.ID).Scan(&stuStatus, &stuMethod)
				c.AlreadySubmitted = stuStatus != ""
				c.StudentAttendanceStatus = stuStatus
				c.VerificationMethod = stuMethod
			}
			continue
		}

		// Check recently expired or closed session (within 2 hours for expired, 15 minutes for closed)
		var endedID int
		if c.TeacherID > 0 {
			db.QueryRow(`SELECT id FROM attendance_sessions
				WHERE teacher_id = ? AND academic_session_id = ? AND class_id = ? AND section_id = ? AND subject_id = ?
				  AND ((status = 'EXPIRED' AND (expires_at = '' OR expires_at >= datetime('now', '-2 hours')))
				       OR (status = 'STOPPED' AND updated_at >= datetime('now', '-15 minutes')))
				ORDER BY id DESC LIMIT 1`,
				c.TeacherID, c.AcademicSessionID, c.ClassID, c.SectionID, c.SubjectID).Scan(&endedID)
		} else {
			db.QueryRow(`SELECT id FROM attendance_sessions
				WHERE academic_session_id = ? AND class_id = ? AND section_id = ? AND subject_id = ?
				  AND ((status = 'EXPIRED' AND (expires_at = '' OR expires_at >= datetime('now', '-2 hours')))
				       OR (status = 'STOPPED' AND updated_at >= datetime('now', '-15 minutes')))
				ORDER BY id DESC LIMIT 1`,
				c.AcademicSessionID, c.ClassID, c.SectionID, c.SubjectID).Scan(&endedID)
		}
		if endedID > 0 {
			if endDTO, err := loadAttendanceSessionDTO(endedID); err == nil {
				if c.TeacherID == 0 && endDTO.TeacherID > 0 {
					c.TeacherID = endDTO.TeacherID
					c.TeacherName = endDTO.TeacherName
				}
				c.Session = &endDTO
				var stuStatus, stuMethod string
				_ = db.QueryRow(`SELECT status, COALESCE(verification_method, '') FROM attendance
					WHERE student_id = ? AND attendance_session_id = ? LIMIT 1`,
					s.ID, endDTO.ID).Scan(&stuStatus, &stuMethod)
				if endDTO.Status == "STOPPED" {
					c.FaceAttendanceStatus = "CLOSED"
					c.Closed = true
					c.AlreadySubmitted = strings.EqualFold(stuStatus, "Present") || strings.EqualFold(stuStatus, "Late")
					c.StudentAttendanceStatus = stuStatus
					c.VerificationMethod = stuMethod
				} else {
					c.FaceAttendanceStatus = "EXPIRED"
					c.Expired = true
					if stuStatus == "" {
						stuStatus = "Absent"
					}
					c.AlreadySubmitted = strings.EqualFold(stuStatus, "Present") || strings.EqualFold(stuStatus, "Late")
					c.StudentAttendanceStatus = stuStatus
					c.VerificationMethod = stuMethod
				}
			}
		}
	}
	return list
}

func studentAttendanceSessionDetail(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid attendance session ID")
		return
	}
	expireOverdueAttendanceSessions()
	dto, err := loadAttendanceSessionDTO(id)
	if err != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}
	if !studentIsEnrolledInCourse(s.ID, dto.ClassID, dto.SectionID, dto.SubjectID, dto.AcademicSessionID) {
		sendError(w, 403, "You are not enrolled in this course and section")
		return
	}

	var stuStatus, stuMethod, stuVerifiedAt string
	_ = db.QueryRow(`SELECT status, COALESCE(verification_method, ''), COALESCE(verified_at, '')
		FROM attendance WHERE student_id = ? AND attendance_session_id = ? LIMIT 1`,
		s.ID, dto.ID).Scan(&stuStatus, &stuMethod, &stuVerifiedAt)
	if dto.Status == "EXPIRED" && stuStatus == "" {
		stuStatus = "Absent"
	}

	faceStatus := loadStudentFaceStatus(s)
	sendJSON(w, 200, map[string]any{
		"student": map[string]any{
			"id":           s.ID,
			"name":         s.Name,
			"roll":         s.Roll,
			"class_name":   s.ClassName,
			"section_name": s.SectionName,
			"session_name": s.SessionName,
		},
		"session":                   dto,
		"active":                    dto.Status == "ACTIVE" && dto.RemainingSeconds > 0,
		"expired":                   dto.Status == "EXPIRED",
		"closed":                    dto.Status == "STOPPED",
		"paused":                    dto.Status == "PAUSED",
		"already_submitted":         stuStatus != "" && (strings.EqualFold(stuStatus, "Present") || strings.EqualFold(stuStatus, "Late") || dto.Status != "EXPIRED"),
		"student_attendance_status": stuStatus,
		"verification_method":       stuMethod,
		"submitted_at":              stuVerifiedAt,
		"face_registered":           faceStatus.Registered,
		"biometric_enabled":         faceStatus.BiometricEnabled,
	})
}

func studentCourses(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	faceStatus := loadStudentFaceStatus(s)
	courses := loadStudentCoursesData(s)
	sendJSON(w, 200, map[string]any{
		"student_id":        s.ID,
		"class_id":          s.ClassID,
		"section_id":        s.SectionID,
		"face_registered":   faceStatus.Registered,
		"biometric_enabled": faceStatus.BiometricEnabled,
		"courses":           courses,
	})
}

func studentActiveAttendanceSession(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	faceStatus := loadStudentFaceStatus(s)
	courses := loadStudentCoursesData(s)

	// Pick highest-priority enrolled course session for backward-compatible top-level fields:
	// 1) ACTIVE & not yet submitted, 2) ACTIVE & already submitted, 3) PAUSED, 4) recently EXPIRED.
	var picked *StudentCourseDTO
	pickScore := func(c *StudentCourseDTO) int {
		if c.Session == nil {
			return 0
		}
		if c.Active && !c.AlreadySubmitted {
			return 4
		}
		if c.Active {
			return 3
		}
		if c.FaceAttendanceStatus == "PAUSED" {
			return 2
		}
		if c.Expired {
			return 1
		}
		return 0
	}
	for i := range courses {
		if pickScore(&courses[i]) > 0 {
			if picked == nil || pickScore(&courses[i]) > pickScore(picked) {
				picked = &courses[i]
			}
		}
	}

	if picked == nil {
		sendJSON(w, 200, map[string]any{
			"active":            false,
			"expired":           false,
			"message":           "No Active Attendance Session.",
			"session":           nil,
			"already_submitted": false,
			"face_registered":   faceStatus.Registered,
			"biometric_enabled": faceStatus.BiometricEnabled,
			"courses":           courses,
		})
		return
	}

	if picked.Expired {
		banner := "Your Attendance: " + strings.ToUpper(picked.StudentAttendanceStatus)
		sendJSON(w, 200, map[string]any{
			"active":                    false,
			"expired":                   true,
			"closed":                    false,
			"session_status":            "EXPIRED",
			"message":                   "Attendance Time Expired",
			"session":                   picked.Session,
			"already_submitted":         picked.AlreadySubmitted,
			"student_attendance_status": picked.StudentAttendanceStatus,
			"verification_method":       picked.VerificationMethod,
			"status_banner":             banner,
			"face_registered":           faceStatus.Registered,
			"biometric_enabled":         faceStatus.BiometricEnabled,
			"courses":                   courses,
		})
		return
	}

	if picked.Closed {
		sendJSON(w, 200, map[string]any{
			"active":                    false,
			"expired":                   false,
			"closed":                    true,
			"session_status":            "STOPPED",
			"message":                   "Attendance Session Closed by Teacher.",
			"session":                   picked.Session,
			"already_submitted":         picked.AlreadySubmitted,
			"student_attendance_status": picked.StudentAttendanceStatus,
			"verification_method":       picked.VerificationMethod,
			"face_registered":           faceStatus.Registered,
			"biometric_enabled":         faceStatus.BiometricEnabled,
			"courses":                   courses,
		})
		return
	}

	if picked.FaceAttendanceStatus == "PAUSED" {
		sendJSON(w, 200, map[string]any{
			"active":                    false,
			"expired":                   false,
			"session_status":            "PAUSED",
			"message":                   "Attendance Session is Paused by Teacher.",
			"session":                   picked.Session,
			"already_submitted":         picked.AlreadySubmitted,
			"student_attendance_status": picked.StudentAttendanceStatus,
			"verification_method":       picked.VerificationMethod,
			"face_registered":           faceStatus.Registered,
			"biometric_enabled":         faceStatus.BiometricEnabled,
			"courses":                   courses,
		})
		return
	}

	sendJSON(w, 200, map[string]any{
		"active":                    true,
		"expired":                   false,
		"session_status":            picked.Session.Status,
		"message":                   "Face Recognition Attendance is Active.",
		"session":                   picked.Session,
		"already_submitted":         picked.AlreadySubmitted,
		"student_attendance_status": picked.StudentAttendanceStatus,
		"verification_method":       picked.VerificationMethod,
		"face_registered":           faceStatus.Registered,
		"biometric_enabled":         faceStatus.BiometricEnabled,
		"courses":                   courses,
	})
}

func studentSubmitFaceAttendance(w http.ResponseWriter, r *http.Request) {
	s, ok := loggedInStudent(r)
	if !ok {
		sendError(w, 401, "Please log in first")
		return
	}
	if !settingEnabled("biometric_attendance_enabled", "1") {
		sendError(w, 403, "Biometric face attendance is currently disabled. Please ask your teacher for manual attendance.")
		return
	}
	if !bioLimiter.allowAttempt(s.ID, 5) {
		sendError(w, 429, "Too many verification attempts. Please wait a minute or ask your teacher for manual attendance.")
		return
	}

	var f struct {
		AttendanceSessionID int       `json:"attendance_session_id"`
		SubjectID           int       `json:"subject_id"`
		CourseID            int       `json:"course_id"`
		Embedding           []float64 `json:"embedding"`
		LivenessFrames      int       `json:"liveness_frames"`
	}
	if readJSON(r, &f) != nil || f.AttendanceSessionID <= 0 {
		sendError(w, 400, "attendance_session_id and face embedding are required")
		return
	}

	expireOverdueAttendanceSessions()
	dto, err := loadAttendanceSessionDTO(f.AttendanceSessionID)
	if err != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}

	// Never trust frontend course_id/subject_id: if provided, verify it matches the session's authoritative subject_id
	requestedCourse := f.SubjectID
	if requestedCourse <= 0 {
		requestedCourse = f.CourseID
	}
	if requestedCourse > 0 && requestedCourse != dto.SubjectID {
		sendError(w, 403, "Course mismatch for this attendance session")
		return
	}

	switch dto.Status {
	case "PAUSED":
		sendError(w, 409, "Attendance session is currently paused")
		return
	case "STOPPED":
		sendError(w, 409, "Attendance session has been stopped")
		return
	case "EXPIRED":
		sendError(w, 410, "Attendance session has expired")
		return
	case "ACTIVE":
	default:
		sendError(w, 409, "Attendance session is not active")
		return
	}

	// Enforce strict class, section, academic session, and course enrollment from DB (never trust frontend!)
	if !studentIsEnrolledInCourse(s.ID, dto.ClassID, dto.SectionID, dto.SubjectID, dto.AcademicSessionID) {
		sendError(w, 403, "You are not enrolled in this course and section")
		return
	}

	// Check duplicate attendance strictly for this session before decrypting/matching
	var dup int
	db.QueryRow(`SELECT COUNT(*) FROM attendance WHERE student_id = ? AND attendance_session_id = ?`,
		s.ID, dto.ID).Scan(&dup)
	if dup > 0 {
		sendError(w, 409, "Attendance has already been submitted for this session")
		return
	}

	maxRetries := biometricMaxRetries()
	if bioLimiter.failCount(dto.ID, s.ID) >= maxRetries {
		sendError(w, 429, "Maximum verification retries reached for this session. Please request manual teacher verification.")
		return
	}

	if err := validateEmbedding(f.Embedding); err != nil {
		sendError(w, 400, "Invalid face scan data: "+err.Error())
		return
	}

	// Load ONLY the authenticated student's registered biometric profile
	var encryptedTpl, consentStatus, expiresAt string
	var isActive int
	err = db.QueryRow(`SELECT encrypted_face_template, consent_status, is_active, retention_expires_at
		FROM student_face_profiles WHERE student_id = ?`, s.ID).
		Scan(&encryptedTpl, &consentStatus, &isActive, &expiresAt)
	if err != nil || isActive != 1 || consentStatus != "GRANTED" || encryptedTpl == "" {
		sendError(w, 400, "Your face is not registered. Please use Register My Face or ask your teacher for manual attendance.")
		return
	}
	if expiresAt != "" && expiresAt < time.Now().UTC().Format("2006-01-02 15:04:05") {
		sendError(w, 400, "Your biometric registration has expired. Please re-register or ask your teacher for manual verification.")
		return
	}

	storedVec, err := decryptEmbedding(encryptedTpl)
	if err != nil {
		sendError(w, 500, "Failed to verify biometric profile")
		return
	}

	distance, _ := compareEmbeddings(storedVec, f.Embedding)
	threshold := biometricMatchThreshold()
	if distance > threshold {
		fails := bioLimiter.recordFailure(dto.ID, s.ID)
		remaining := max(0, maxRetries-fails)
		// Never mark student absent on verification failure; never log embedding vectors!
		insertAuditLog("STUDENT", s.ID, s.Roll, "FACE_ATTENDANCE_FAILED", "attendance_session", dto.ID,
			fmt.Sprintf("Face verification failed for session %s (attempt %d/%d)", dto.SessionCode, fails, maxRetries))
		sendJSON(w, 401, map[string]any{
			"error":              "Face Not Matched. Please Try Again.",
			"attempts_remaining": remaining,
			"manual_alternative": true,
		})
		return
	}

	bioLimiter.resetFailures(dto.ID, s.ID)

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	// Re-check session status, timer expiry, and duplicate prevention inside transaction
	var curStatus, curExpiresAt string
	if tx.QueryRow("SELECT status, expires_at FROM attendance_sessions WHERE id = ?", dto.ID).Scan(&curStatus, &curExpiresAt) != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}
	if curExpiresAt != "" && curExpiresAt <= time.Now().UTC().Format("2006-01-02 15:04:05") {
		tx.Exec("UPDATE attendance_sessions SET status = 'EXPIRED', end_time = CASE WHEN end_time = '' THEN expires_at ELSE end_time END, updated_at = datetime('now') WHERE id = ?", dto.ID)
		tx.Commit()
		sendError(w, 410, "Face attendance timer has expired")
		return
	}
	if curStatus != "ACTIVE" {
		sendError(w, 409, "Attendance session is no longer active")
		return
	}

	var subParam any = nil
	if dto.SubjectID > 0 {
		subParam = dto.SubjectID
	}

	if _, err := tx.Exec(`INSERT INTO attendance (
			student_id, class_id, section_id, teacher_id, subject_id, academic_session_id,
			attendance_session_id, attendance_date, status, verification_method, verified_at, remarks, taken_by_admin, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'Present', 'FACE', datetime('now'), 'Verified via face recognition', 0, datetime('now'), datetime('now'))`,
		s.ID, dto.ClassID, dto.SectionID, dto.TeacherID, subParam, dto.AcademicSessionID,
		dto.ID, dto.AttendanceDate); err != nil {
		sendError(w, 409, "Attendance has already been submitted for this session")
		return
	}

	insertAuditLogTx(tx, "STUDENT", s.ID, s.Roll, "FACE_ATTENDANCE_SUBMITTED", "attendance_session", dto.ID,
		fmt.Sprintf("Face attendance submitted for session %s (distance=%.3f)", dto.SessionCode, distance))

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}

	sendJSON(w, 200, map[string]any{
		"ok":                  true,
		"message":             "Attendance Submitted Successfully!",
		"status":              "Present",
		"verification_method": "FACE",
		"attendance_date":     dto.AttendanceDate,
		"session_code":        dto.SessionCode,
		"attendance_session_id": dto.ID,
		"subject_id":          dto.SubjectID,
		"subject_name":        dto.SubjectName,
		"teacher_id":          dto.TeacherID,
		"teacher_name":        dto.TeacherName,
	})
}

func adminGetAttendanceSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid attendance session ID")
		return
	}
	dto, err := loadAttendanceSessionDTO(id)
	if err != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}
	payload, err := buildLiveSessionPayload(dto)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, payload)
}

func adminManualVerifyInSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		sendError(w, 400, "Invalid attendance session ID")
		return
	}
	dto, err := loadAttendanceSessionDTO(id)
	if err != nil {
		sendError(w, 404, "Attendance session not found")
		return
	}
	var f struct {
		StudentID int    `json:"student_id"`
		Status    string `json:"status"`
		Remarks   string `json:"remarks"`
	}
	if readJSON(r, &f) != nil || f.StudentID <= 0 {
		sendError(w, 400, "student_id is required")
		return
	}
	if strings.TrimSpace(f.Status) == "" {
		f.Status = "Present"
	}
	if !validAttendanceStatus(f.Status) {
		sendError(w, 400, "Status must be Present, Absent, Late, or Leave")
		return
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	var enrolled int
	if tx.QueryRow(`SELECT COUNT(*) FROM student_class_assignments
		WHERE student_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?`,
		f.StudentID, dto.ClassID, dto.SectionID, dto.AcademicSessionID).Scan(&enrolled) != nil || enrolled == 0 {
		sendError(w, 400, "Student is not enrolled in this class and section")
		return
	}

	var subParam any = nil
	if dto.SubjectID > 0 {
		subParam = dto.SubjectID
	}

	rem := strings.TrimSpace(f.Remarks)
	if rem == "" {
		rem = "Manually verified/corrected by Admin"
	}

	var existingID int
	var existingStatus, existingMethod string
	_ = tx.QueryRow(`SELECT id, status, verification_method FROM attendance
		WHERE student_id = ? AND attendance_session_id = ?`,
		f.StudentID, dto.ID).Scan(&existingID, &existingStatus, &existingMethod)

	if existingID > 0 {
		if _, err := tx.Exec(`UPDATE attendance SET status = ?, verification_method = 'MANUAL',
			remarks = ?, taken_by_admin = 1, verified_at = datetime('now'), updated_at = datetime('now')
			WHERE id = ?`, f.Status, rem, existingID); err != nil {
			sendError(w, 500, "Failed to update attendance")
			return
		}
		tx.Exec(`INSERT INTO attendance_edit_history (
				attendance_id, student_id, attendance_session_id, teacher_id, edited_by_role, edited_by_label,
				previous_status, new_status, previous_method, new_method, remarks
			) VALUES (?, ?, ?, NULL, 'ADMIN', ?, ?, ?, ?, 'MANUAL', ?)`,
			existingID, f.StudentID, dto.ID, getEnv("ADMIN_USERNAME", "admin"), existingStatus, f.Status, existingMethod, rem)
	} else {
		if _, err := tx.Exec(`INSERT INTO attendance (
				student_id, class_id, section_id, teacher_id, subject_id, academic_session_id,
				attendance_session_id, attendance_date, status, verification_method, verified_at, remarks, taken_by_admin, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'MANUAL', datetime('now'), ?, 1, datetime('now'), datetime('now'))`,
			f.StudentID, dto.ClassID, dto.SectionID, dto.TeacherID, subParam, dto.AcademicSessionID,
			dto.ID, dto.AttendanceDate, f.Status, rem); err != nil {
			sendError(w, 500, "Failed to save attendance")
			return
		}
	}
	_ = sql.ErrNoRows

	insertAuditLogTx(tx, "ADMIN", 0, getEnv("ADMIN_USERNAME", "admin"), "ADMIN_MANUAL_ATTENDANCE_VERIFIED", "attendance_session", dto.ID,
		fmt.Sprintf("Admin verified/corrected student_id=%d as %s in session %s (%s)", f.StudentID, f.Status, dto.SessionCode, rem))

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}

	updated, _ := loadAttendanceSessionDTO(dto.ID)
	payload, err := buildLiveSessionPayload(updated)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, payload)
}
