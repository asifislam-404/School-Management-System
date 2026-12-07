package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// ===================== Teacher Authorization Helpers =====================

func teacherHasSectionAccess(teacherID, classID, sectionID, sessionID int) bool {
	var found int
	err := db.QueryRow(`SELECT 1 FROM teacher_class_assignments
		WHERE teacher_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?
		UNION ALL
		SELECT 1 FROM teacher_subject_assignments
		WHERE teacher_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?
		LIMIT 1`,
		teacherID, classID, sectionID, sessionID,
		teacherID, classID, sectionID, sessionID).Scan(&found)
	return err == nil && found == 1
}

func teacherHasSubjectAccess(teacherID, classID, sectionID, subjectID, sessionID int) bool {
	var found int
	err := db.QueryRow(`SELECT 1 FROM teacher_subject_assignments
		WHERE teacher_id = ? AND class_id = ? AND section_id = ? AND subject_id = ? AND academic_session_id = ?
		LIMIT 1`, teacherID, classID, sectionID, subjectID, sessionID).Scan(&found)
	return err == nil && found == 1
}

func studentIsEnrolledInCourse(studentID, classID, sectionID, subjectID, sessionID int) bool {
	var found int
	if subjectID > 0 {
		err := db.QueryRow(`SELECT 1 FROM student_class_assignments sca
			JOIN student_subject_assignments ssa
			  ON ssa.student_id = sca.student_id
			 AND ssa.academic_session_id = sca.academic_session_id
			 AND ssa.class_id = sca.class_id
			 AND ssa.section_id = sca.section_id
			WHERE sca.student_id = ? AND sca.class_id = ? AND sca.section_id = ? AND sca.academic_session_id = ?
			  AND ssa.subject_id = ?
			LIMIT 1`, studentID, classID, sectionID, sessionID, subjectID).Scan(&found)
		return err == nil && found == 1
	}
	err := db.QueryRow(`SELECT 1 FROM student_class_assignments
		WHERE student_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?
		LIMIT 1`, studentID, classID, sectionID, sessionID).Scan(&found)
	return err == nil && found == 1
}

func teacherAssignmentsFor(teacherID, sessionID int) []TeacherAssignmentDTO {
	where, args := "tsa.teacher_id = ?", []any{teacherID}
	if sessionID > 0 {
		where += " AND tsa.academic_session_id = ?"
		args = append(args, sessionID)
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
		WHERE `+where+`
		ORDER BY ses.is_active DESC, c.code, sec.code, sub.name`, args...)
	if err != nil {
		return []TeacherAssignmentDTO{}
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
	return list
}

func settingEnabled(key, fallback string) bool {
	var val string
	if err := db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&val); err != nil {
		return fallback == "1"
	}
	return val == "1"
}

// ===================== Teacher Dashboard Endpoints =====================

func teacherMe(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	assignments := teacherAssignmentsFor(t.ID, sesID)

	// Also include any class-only assignments (without specific subjects yet)
	type classSecDTO struct {
		ClassID           int    `json:"class_id"`
		ClassCode         int    `json:"class_code"`
		ClassName         string `json:"class_name"`
		SectionID         int    `json:"section_id"`
		SectionCode       int    `json:"section_code"`
		SectionName       string `json:"section_name"`
		AcademicSessionID int    `json:"academic_session_id"`
		SessionName       string `json:"session_name"`
		IsClassTeacher    bool   `json:"is_class_teacher"`
		StudentCount      int    `json:"student_count"`
	}
	cRows, err := db.Query(`SELECT tca.class_id, c.code, c.name, tca.section_id, sec.code, sec.name,
		tca.academic_session_id, ses.name, tca.is_class_teacher,
		(SELECT COUNT(*) FROM student_class_assignments sca
			WHERE sca.class_id = tca.class_id AND sca.section_id = tca.section_id AND sca.academic_session_id = tca.academic_session_id)
		FROM teacher_class_assignments tca
		JOIN classes c ON c.id = tca.class_id
		JOIN sections sec ON sec.id = tca.section_id
		JOIN academic_sessions ses ON ses.id = tca.academic_session_id
		WHERE tca.teacher_id = ?
		ORDER BY ses.is_active DESC, c.code, sec.code`, t.ID)
	classSections := []classSecDTO{}
	if err == nil {
		for cRows.Next() {
			var cs classSecDTO
			var ct int
			cRows.Scan(&cs.ClassID, &cs.ClassCode, &cs.ClassName, &cs.SectionID, &cs.SectionCode, &cs.SectionName,
				&cs.AcademicSessionID, &cs.SessionName, &ct, &cs.StudentCount)
			cs.IsClassTeacher = ct == 1
			classSections = append(classSections, cs)
		}
		cRows.Close()
	}

	sendJSON(w, 200, map[string]any{
		"teacher":        t,
		"assignments":    assignments,
		"class_sections": classSections,
		"permissions": map[string]bool{
			"can_edit_attendance": settingEnabled("teacher_can_edit_attendance", "1"),
			"can_edit_marks":      settingEnabled("teacher_can_edit_marks", "1"),
		},
	})
}

func teacherListAssignments(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	sendJSON(w, 200, teacherAssignmentsFor(t.ID, sesID))
}

type TeacherCourseDTO struct {
	AssignmentID      int                   `json:"assignment_id"`
	TeacherID         int                   `json:"teacher_id"`
	ClassID           int                   `json:"class_id"`
	ClassCode         int                   `json:"class_code"`
	ClassName         string                `json:"class_name"`
	SectionID         int                   `json:"section_id"`
	SectionCode       int                   `json:"section_code"`
	SectionName       string                `json:"section_name"`
	SubjectID         int                   `json:"subject_id"`
	SubjectName       string                `json:"subject_name"`
	SubjectCode       string                `json:"subject_code"`
	AcademicSessionID int                   `json:"academic_session_id"`
	SessionName       string                `json:"session_name"`
	IsClassTeacher    bool                  `json:"is_class_teacher"`
	EnrolledStudents  int                   `json:"enrolled_students"`
	ActiveSession     *AttendanceSessionDTO `json:"active_session"`
	LatestSession     *AttendanceSessionDTO `json:"latest_session"`
}

func teacherListCourses(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	expireOverdueAttendanceSessions()
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	where, args := "tsa.teacher_id = ?", []any{t.ID}
	if sesID > 0 {
		where += " AND tsa.academic_session_id = ?"
		args = append(args, sesID)
	}

	rows, err := db.Query(`SELECT tsa.id, tsa.teacher_id,
		tsa.class_id, c.code, c.name,
		tsa.section_id, sec.code, sec.name,
		tsa.subject_id, sub.name, sub.code,
		tsa.academic_session_id, ses.name,
		COALESCE((SELECT tca.is_class_teacher FROM teacher_class_assignments tca
			WHERE tca.teacher_id = tsa.teacher_id AND tca.class_id = tsa.class_id
			AND tca.section_id = tsa.section_id AND tca.academic_session_id = tsa.academic_session_id LIMIT 1), 0),
		(SELECT COUNT(*) FROM student_subject_assignments ssa
			JOIN student_class_assignments sca ON sca.student_id = ssa.student_id
				AND sca.academic_session_id = ssa.academic_session_id
				AND sca.class_id = ssa.class_id AND sca.section_id = ssa.section_id
			WHERE ssa.academic_session_id = tsa.academic_session_id
			  AND ssa.class_id = tsa.class_id AND ssa.section_id = tsa.section_id AND ssa.subject_id = tsa.subject_id)
		FROM teacher_subject_assignments tsa
		JOIN classes c ON c.id = tsa.class_id
		JOIN sections sec ON sec.id = tsa.section_id
		JOIN subjects sub ON sub.id = tsa.subject_id
		JOIN academic_sessions ses ON ses.id = tsa.academic_session_id
		WHERE `+where+`
		ORDER BY ses.is_active DESC, c.code, sec.code, sub.name`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()

	courses := []TeacherCourseDTO{}
	for rows.Next() {
		var c TeacherCourseDTO
		var ct int
		rows.Scan(&c.AssignmentID, &c.TeacherID,
			&c.ClassID, &c.ClassCode, &c.ClassName,
			&c.SectionID, &c.SectionCode, &c.SectionName,
			&c.SubjectID, &c.SubjectName, &c.SubjectCode,
			&c.AcademicSessionID, &c.SessionName, &ct, &c.EnrolledStudents)
		c.IsClassTeacher = ct == 1

		var activeID int
		if db.QueryRow(`SELECT id FROM attendance_sessions
			WHERE teacher_id = ? AND academic_session_id = ? AND class_id = ? AND section_id = ? AND subject_id = ?
			  AND status IN ('ACTIVE', 'PAUSED')
			  AND (expires_at = '' OR expires_at > datetime('now'))
			ORDER BY id DESC LIMIT 1`,
			t.ID, c.AcademicSessionID, c.ClassID, c.SectionID, c.SubjectID).Scan(&activeID) == nil && activeID > 0 {
			if dto, err := loadAttendanceSessionDTOWithCounts(activeID); err == nil {
				c.ActiveSession = &dto
			}
		}

		var latestID int
		if db.QueryRow(`SELECT id FROM attendance_sessions
			WHERE teacher_id = ? AND academic_session_id = ? AND class_id = ? AND section_id = ? AND subject_id = ?
			ORDER BY id DESC LIMIT 1`,
			t.ID, c.AcademicSessionID, c.ClassID, c.SectionID, c.SubjectID).Scan(&latestID) == nil && latestID > 0 {
			if dto, err := loadAttendanceSessionDTOWithCounts(latestID); err == nil {
				c.LatestSession = &dto
			}
		}
		courses = append(courses, c)
	}
	sendJSON(w, 200, courses)
}

func teacherListStudents(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}
	cid, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	sid, _ := strconv.Atoi(r.URL.Query().Get("section_id"))
	subID, _ := strconv.Atoi(r.URL.Query().Get("subject_id"))
	if cid <= 0 || sid <= 0 {
		sendError(w, 400, "class_id and section_id are required")
		return
	}
	if !teacherHasSectionAccess(t.ID, cid, sid, sesID) {
		sendError(w, 403, "You are not assigned to this class and section")
		return
	}
	if subID > 0 && !teacherHasSubjectAccess(t.ID, cid, sid, subID, sesID) {
		sendError(w, 403, "You are not assigned to this course in this section")
		return
	}

	subJoin := ""
	args := []any{}
	if subID > 0 {
		subJoin = `JOIN student_subject_assignments ssa ON ssa.student_id = sca.student_id
			AND ssa.academic_session_id = sca.academic_session_id
			AND ssa.class_id = sca.class_id AND ssa.section_id = sca.section_id AND ssa.subject_id = ? `
		args = append(args, subID)
	}
	args = append(args, sesID, cid, sid)

	rows, err := db.Query(`SELECT s.id, s.roll, s.name, c.code, sec.code, sca.class_roll,
		sca.class_id, sca.section_id, sca.academic_session_id,
		c.name, sec.name, ses.name,
		s.gender, s.date_of_birth, s.religion, s.father_name, s.mother_name, s.blood_group, s.phone, s.address,
		COALESCE(sca.created_at, '')
		FROM student_class_assignments sca
		`+subJoin+`
		JOIN students s ON s.id = sca.student_id
		JOIN classes c ON c.id = sca.class_id
		JOIN sections sec ON sec.id = sca.section_id
		JOIN academic_sessions ses ON ses.id = sca.academic_session_id
		WHERE sca.academic_session_id = ? AND sca.class_id = ? AND sca.section_id = ?
		ORDER BY sca.class_roll`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []Student{}
	for rows.Next() {
		if st, err := scanStudent(rows); err == nil {
			list = append(list, st)
		}
	}
	sendJSON(w, 200, list)
}

func teacherGetAttendance(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	expireOverdueAttendanceSessions()
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}
	cid, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	sid, _ := strconv.Atoi(r.URL.Query().Get("section_id"))
	subID, _ := strconv.Atoi(r.URL.Query().Get("subject_id"))
	attDate := strings.TrimSpace(r.URL.Query().Get("date"))

	if cid <= 0 || sid <= 0 {
		sendError(w, 400, "class_id and section_id are required")
		return
	}
	if !teacherHasSectionAccess(t.ID, cid, sid, sesID) {
		sendError(w, 403, "You are not assigned to this class and section")
		return
	}
	if subID > 0 && !teacherHasSubjectAccess(t.ID, cid, sid, subID, sesID) {
		sendError(w, 403, "You are not assigned to this subject in this section")
		return
	}

	// If date is given, return the section sheet (all section students + existing attendance status if already taken)
	if attDate != "" && r.URL.Query().Get("history") != "1" {
		type sheetRow struct {
			StudentID          int    `json:"student_id"`
			Roll               string `json:"roll"`
			ClassRoll          int    `json:"class_roll"`
			Name               string `json:"name"`
			Status             string `json:"status"`
			VerificationMethod string `json:"verification_method"`
			VerifiedAt         string `json:"verified_at"`
			Remarks            string `json:"remarks"`
			Submitted          bool   `json:"submitted"`
		}
		var subCond, subEnrollJoin string
		args := []any{sesID, attDate}
		if subID > 0 {
			subCond = "a.subject_id = ? AND (a.teacher_id = ? OR a.taken_by_admin = 1 OR a.teacher_id IS NULL)"
			args = append(args, subID, t.ID)
			subEnrollJoin = `JOIN student_subject_assignments ssa ON ssa.student_id = sca.student_id
				AND ssa.academic_session_id = sca.academic_session_id
				AND ssa.class_id = sca.class_id AND ssa.section_id = sca.section_id AND ssa.subject_id = ? `
			args = append(args, subID)
		} else {
			subCond = "a.subject_id IS NULL"
		}
		args = append(args, sesID, cid, sid)

		rows, err := db.Query(`SELECT s.id, s.roll, sca.class_roll, s.name, COALESCE(a.status, ''), COALESCE(a.verification_method, ''), COALESCE(a.verified_at, ''), COALESCE(a.remarks, ''), CASE WHEN a.id IS NOT NULL THEN 1 ELSE 0 END
			FROM student_class_assignments sca
			`+subEnrollJoin+`
			JOIN students s ON s.id = sca.student_id
			LEFT JOIN attendance a ON a.id = (
				SELECT a2.id FROM attendance a2
				WHERE a2.student_id = sca.student_id
				  AND a2.academic_session_id = ? AND a2.attendance_date = ? AND `+strings.ReplaceAll(subCond, "a.", "a2.")+`
				ORDER BY a2.id DESC LIMIT 1
			)
			WHERE sca.academic_session_id = ? AND sca.class_id = ? AND sca.section_id = ?
			ORDER BY sca.class_roll`, args...)
		if err != nil {
			sendError(w, 500, "Database error")
			return
		}
		defer rows.Close()
		sheet := []sheetRow{}
		alreadySubmitted := false
		for rows.Next() {
			var r sheetRow
			var subInt int
			rows.Scan(&r.StudentID, &r.Roll, &r.ClassRoll, &r.Name, &r.Status, &r.VerificationMethod, &r.VerifiedAt, &r.Remarks, &subInt)
			r.Submitted = subInt == 1
			if r.Submitted {
				alreadySubmitted = true
			}
			sheet = append(sheet, r)
		}
		sendJSON(w, 200, map[string]any{
			"already_submitted":   alreadySubmitted,
			"can_edit_attendance": settingEnabled("teacher_can_edit_attendance", "1"),
			"students":            sheet,
		})
		return
	}

	// Otherwise return attendance history for this section / course
	where := []string{"a.academic_session_id = ?", "a.class_id = ?", "a.section_id = ?"}
	args := []any{sesID, cid, sid}
	if subID > 0 {
		where = append(where, "a.subject_id = ?", "(a.teacher_id = ? OR a.taken_by_admin = 1 OR a.teacher_id IS NULL)")
		args = append(args, subID, t.ID)
	} else {
		where = append(where, "(a.teacher_id = ? OR EXISTS (SELECT 1 FROM teacher_class_assignments tca WHERE tca.teacher_id = ? AND tca.class_id = a.class_id AND tca.section_id = a.section_id AND tca.academic_session_id = a.academic_session_id AND tca.is_class_teacher = 1))")
		args = append(args, t.ID, t.ID)
	}
	if attDate != "" {
		where = append(where, "a.attendance_date = ?")
		args = append(args, attDate)
	}
	if from := strings.TrimSpace(r.URL.Query().Get("from")); from != "" {
		where = append(where, "a.attendance_date >= ?")
		args = append(args, from)
	}
	if to := strings.TrimSpace(r.URL.Query().Get("to")); to != "" {
		where = append(where, "a.attendance_date <= ?")
		args = append(args, to)
	}

	rows, err := db.Query(`SELECT a.id, a.student_id, s.roll, s.name, s.class_roll,
		a.class_id, c.name, a.section_id, sec.name,
		COALESCE(a.teacher_id, 0), COALESCE(t.name, 'Admin'),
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
		ORDER BY a.attendance_date DESC, s.class_roll`, args...)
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

func teacherSubmitAttendance(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	teacherSaveAttendanceInternal(w, r, t, false)
}

func teacherUpdateAttendance(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	teacherSaveAttendanceInternal(w, r, t, true)
}

func teacherSaveAttendanceInternal(w http.ResponseWriter, r *http.Request, t TeacherAccount, isUpdate bool) {
	var f struct {
		AcademicSessionID   int    `json:"academic_session_id"`
		ClassID             int    `json:"class_id"`
		SectionID           int    `json:"section_id"`
		SubjectID           int    `json:"subject_id"`
		AttendanceSessionID int    `json:"attendance_session_id"`
		AttendanceDate      string `json:"attendance_date"`
		Records             []struct {
			StudentID int    `json:"student_id"`
			Status    string `json:"status"`
			Remarks   string `json:"remarks"`
		} `json:"records"`
	}
	if readJSON(r, &f) != nil || f.ClassID <= 0 || f.SectionID <= 0 || strings.TrimSpace(f.AttendanceDate) == "" || len(f.Records) == 0 {
		sendError(w, 400, "Academic session, class, section, date and student attendance records are required")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = activeSessionID()
	}

	// Enforce authorization: teacher must be assigned to this class, section & session
	if !teacherHasSectionAccess(t.ID, f.ClassID, f.SectionID, f.AcademicSessionID) {
		sendError(w, 403, "You are not authorized to take attendance for this class or section")
		return
	}
	if f.SubjectID > 0 && !teacherHasSubjectAccess(t.ID, f.ClassID, f.SectionID, f.SubjectID, f.AcademicSessionID) {
		sendError(w, 403, "You are not authorized to take attendance for this subject in this section")
		return
	}

	if isUpdate && !settingEnabled("teacher_can_edit_attendance", "1") {
		sendError(w, 403, "Editing previously submitted attendance is not permitted by Admin")
		return
	}

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	var subParam any = nil
	subMatch := 0
	if f.SubjectID > 0 {
		subParam = f.SubjectID
		subMatch = f.SubjectID
	}

	for _, rec := range f.Records {
		if !validAttendanceStatus(rec.Status) {
			sendError(w, 400, "Attendance status must be Present, Absent, Late or Leave")
			return
		}
		// Enforce section-level and course-level student membership
		var enrolled int
		if f.SubjectID > 0 {
			if tx.QueryRow(`SELECT COUNT(*) FROM student_class_assignments sca
				JOIN student_subject_assignments ssa
				  ON ssa.student_id = sca.student_id AND ssa.academic_session_id = sca.academic_session_id
				 AND ssa.class_id = sca.class_id AND ssa.section_id = sca.section_id
				WHERE sca.student_id = ? AND sca.class_id = ? AND sca.section_id = ? AND sca.academic_session_id = ?
				  AND ssa.subject_id = ?`,
				rec.StudentID, f.ClassID, f.SectionID, f.AcademicSessionID, f.SubjectID).Scan(&enrolled) != nil || enrolled == 0 {
				sendError(w, 403, fmt.Sprintf("Student ID %d is not enrolled in the selected course and section", rec.StudentID))
				return
			}
		} else {
			if tx.QueryRow(`SELECT COUNT(*) FROM student_class_assignments
				WHERE student_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?`,
				rec.StudentID, f.ClassID, f.SectionID, f.AcademicSessionID).Scan(&enrolled) != nil || enrolled == 0 {
				sendError(w, 403, fmt.Sprintf("Student ID %d is not enrolled in the selected class and section", rec.StudentID))
				return
			}
		}

		// Duplicate check
		var existingID, existingSessionID int
		var existingStatus, existingMethod, existingRemarks string
		var dupErr error
		if f.AttendanceSessionID > 0 {
			dupErr = tx.QueryRow(`SELECT id, status, COALESCE(verification_method, 'MANUAL'), remarks, COALESCE(attendance_session_id, 0) FROM attendance
				WHERE student_id = ? AND attendance_session_id = ?`,
				rec.StudentID, f.AttendanceSessionID).
				Scan(&existingID, &existingStatus, &existingMethod, &existingRemarks, &existingSessionID)
		} else if subMatch > 0 {
			dupErr = tx.QueryRow(`SELECT id, status, COALESCE(verification_method, 'MANUAL'), remarks, COALESCE(attendance_session_id, 0) FROM attendance
				WHERE student_id = ? AND attendance_date = ? AND academic_session_id = ? AND subject_id = ?
				  AND (teacher_id = ? OR taken_by_admin = 1 OR teacher_id IS NULL)
				ORDER BY id DESC LIMIT 1`,
				rec.StudentID, f.AttendanceDate, f.AcademicSessionID, subMatch, t.ID).
				Scan(&existingID, &existingStatus, &existingMethod, &existingRemarks, &existingSessionID)
		} else {
			dupErr = tx.QueryRow(`SELECT id, status, COALESCE(verification_method, 'MANUAL'), remarks, COALESCE(attendance_session_id, 0) FROM attendance
				WHERE student_id = ? AND attendance_date = ? AND academic_session_id = ? AND subject_id IS NULL
				ORDER BY id DESC LIMIT 1`,
				rec.StudentID, f.AttendanceDate, f.AcademicSessionID).
				Scan(&existingID, &existingStatus, &existingMethod, &existingRemarks, &existingSessionID)
		}
		if dupErr == nil && existingID > 0 {
			if !isUpdate {
				sendError(w, 409, "Attendance has already been submitted for this date, section and academic session")
				return
			}
			newRemarks := strings.TrimSpace(rec.Remarks)
			// Only update and log edit history when status, remarks, or manual override actually changed,
			// or when transitioning a FACE record to MANUAL.
			if existingStatus != rec.Status || newRemarks != existingRemarks || existingMethod == "FACE" || existingMethod == "FACE_RECOGNITION" {
				if _, err := tx.Exec(`UPDATE attendance SET status = ?, remarks = ?, verification_method = 'MANUAL', teacher_id = ?, modified_by = ?, verified_at = CASE WHEN verified_at = '' THEN datetime('now') ELSE verified_at END, updated_at = datetime('now')
					WHERE id = ?`, rec.Status, newRemarks, t.ID, t.ID, existingID); err != nil {
					sendError(w, 500, "Failed to update attendance")
					return
				}
				var sesArg any = nil
				if existingSessionID > 0 {
					sesArg = existingSessionID
				}
				tx.Exec(`INSERT INTO attendance_edit_history (
						attendance_id, student_id, attendance_session_id, teacher_id, edited_by_role, edited_by_label,
						previous_status, new_status, previous_method, new_method, remarks
					) VALUES (?, ?, ?, ?, 'TEACHER', ?, ?, ?, ?, 'MANUAL', ?)`,
					existingID, rec.StudentID, sesArg, t.ID, t.TeacherCode, existingStatus, rec.Status, existingMethod, newRemarks)
			}
		} else {
			if _, err := tx.Exec(`INSERT INTO attendance
				(student_id, class_id, section_id, teacher_id, subject_id, academic_session_id, attendance_date, status, verification_method, verified_at, modified_by, remarks, taken_by_admin, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'MANUAL', datetime('now'), ?, ?, 0, datetime('now'), datetime('now'))`,
				rec.StudentID, f.ClassID, f.SectionID, t.ID, subParam, f.AcademicSessionID, f.AttendanceDate, rec.Status, t.ID, strings.TrimSpace(rec.Remarks)); err != nil {
				sendError(w, 409, "Duplicate attendance record prevented")
				return
			}
		}
	}

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	action := "TEACHER_ATTENDANCE_SUBMITTED"
	if isUpdate {
		action = "TEACHER_ATTENDANCE_UPDATED"
	}
	insertAuditLog("TEACHER", t.ID, t.TeacherCode, action, "section", f.SectionID,
		fmt.Sprintf("Saved %d manual attendance records (class_id=%d, section_id=%d, date=%s)", len(f.Records), f.ClassID, f.SectionID, f.AttendanceDate))
	sendJSON(w, 200, map[string]any{"ok": true, "saved": len(f.Records)})
}

func teacherAttendanceReports(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	expireOverdueAttendanceSessions()
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}
	cid, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	sid, _ := strconv.Atoi(r.URL.Query().Get("section_id"))
	subID, _ := strconv.Atoi(r.URL.Query().Get("subject_id"))
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))

	if cid <= 0 || sid <= 0 {
		sendError(w, 400, "class_id and section_id are required")
		return
	}
	if !teacherHasSectionAccess(t.ID, cid, sid, sesID) {
		sendError(w, 403, "You are not assigned to this class and section")
		return
	}
	if subID > 0 && !teacherHasSubjectAccess(t.ID, cid, sid, subID, sesID) {
		sendError(w, 403, "You are not assigned to this subject in this section")
		return
	}

	attJoin := " AND a.academic_session_id = sca.academic_session_id AND a.class_id = sca.class_id AND a.section_id = sca.section_id"
	subEnrollJoin := ""
	args := []any{}
	if subID > 0 {
		subEnrollJoin = `JOIN student_subject_assignments ssa ON ssa.student_id = sca.student_id
			AND ssa.academic_session_id = sca.academic_session_id
			AND ssa.class_id = sca.class_id AND ssa.section_id = sca.section_id AND ssa.subject_id = ? `
		args = append(args, subID)
		attJoin += " AND a.subject_id = ? AND (a.teacher_id = ? OR a.taken_by_admin = 1 OR a.teacher_id IS NULL)"
		args = append(args, subID, t.ID)
	}
	if from != "" {
		attJoin += " AND a.attendance_date >= ?"
		args = append(args, from)
	}
	if to != "" {
		attJoin += " AND a.attendance_date <= ?"
		args = append(args, to)
	}
	args = append(args, sesID, cid, sid)

	type studentReportRow struct {
		StudentID            int     `json:"student_id"`
		Roll                 string  `json:"roll"`
		ClassRoll            int     `json:"class_roll"`
		Name                 string  `json:"name"`
		TotalClasses         int     `json:"total_classes"`
		TotalPresent         int     `json:"total_present"`
		TotalAbsent          int     `json:"total_absent"`
		TotalLate            int     `json:"total_late"`
		TotalLeave           int     `json:"total_leave"`
		FaceVerified         int     `json:"face_verified"`
		ManualVerified       int     `json:"manual_verified"`
		AttendancePercentage float64 `json:"attendance_percentage"`
	}

	rows, err := db.Query(`SELECT st.id, st.roll, sca.class_roll, st.name,
		COUNT(a.id),
		COALESCE(SUM(CASE WHEN a.status = 'Present' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Absent' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Late' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.status = 'Leave' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.verification_method IN ('FACE', 'FACE_RECOGNITION') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.id IS NOT NULL AND a.verification_method NOT IN ('FACE', 'FACE_RECOGNITION') THEN 1 ELSE 0 END), 0)
		FROM student_class_assignments sca
		`+subEnrollJoin+`
		JOIN students st ON st.id = sca.student_id
		LEFT JOIN attendance a ON a.student_id = sca.student_id `+attJoin+`
		WHERE sca.academic_session_id = ? AND sca.class_id = ? AND sca.section_id = ?
		GROUP BY st.id
		ORDER BY sca.class_roll`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()

	students := []studentReportRow{}
	summary := map[string]any{
		"total_students":  0,
		"total_records":   0,
		"total_present":   0,
		"total_absent":    0,
		"total_late":      0,
		"total_leave":     0,
		"face_verified":   0,
		"manual_verified": 0,
		"percentage":      0.0,
	}
	totRec, totPres, totAbs, totLate, totLeave, totFace, totManual := 0, 0, 0, 0, 0, 0, 0
	for rows.Next() {
		var r studentReportRow
		rows.Scan(&r.StudentID, &r.Roll, &r.ClassRoll, &r.Name,
			&r.TotalClasses, &r.TotalPresent, &r.TotalAbsent, &r.TotalLate, &r.TotalLeave,
			&r.FaceVerified, &r.ManualVerified)
		if r.TotalClasses > 0 {
			r.AttendancePercentage = round2(float64(r.TotalPresent) * 100 / float64(r.TotalClasses))
		}
		students = append(students, r)
		totRec += r.TotalClasses
		totPres += r.TotalPresent
		totAbs += r.TotalAbsent
		totLate += r.TotalLate
		totLeave += r.TotalLeave
		totFace += r.FaceVerified
		totManual += r.ManualVerified
	}
	pct := 0.0
	if totRec > 0 {
		pct = round2(float64(totPres) * 100 / float64(totRec))
	}
	summary["total_students"] = len(students)
	summary["total_records"] = totRec
	summary["total_present"] = totPres
	summary["total_absent"] = totAbs
	summary["total_late"] = totLate
	summary["total_leave"] = totLeave
	summary["face_verified"] = totFace
	summary["manual_verified"] = totManual
	summary["percentage"] = pct

	sendJSON(w, 200, map[string]any{
		"summary":  summary,
		"students": students,
	})
}

type AttendanceEditHistoryDTO struct {
	ID                  int    `json:"id"`
	AttendanceID        int    `json:"attendance_id"`
	StudentID           int    `json:"student_id"`
	StudentRoll         string `json:"student_roll"`
	StudentName         string `json:"student_name"`
	AttendanceDate      string `json:"attendance_date"`
	AttendanceSessionID int    `json:"attendance_session_id"`
	TeacherID           int    `json:"teacher_id"`
	EditedByRole        string `json:"edited_by_role"`
	EditedByLabel       string `json:"edited_by_label"`
	PreviousStatus      string `json:"previous_status"`
	NewStatus           string `json:"new_status"`
	PreviousMethod      string `json:"previous_method"`
	NewMethod           string `json:"new_method"`
	Remarks             string `json:"remarks"`
	EditedAt            string `json:"edited_at"`
}

func teacherAttendanceEditHistory(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}
	cid, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	sid, _ := strconv.Atoi(r.URL.Query().Get("section_id"))
	subID, _ := strconv.Atoi(r.URL.Query().Get("subject_id"))
	if cid <= 0 || sid <= 0 {
		sendError(w, 400, "class_id and section_id are required")
		return
	}
	if !teacherHasSectionAccess(t.ID, cid, sid, sesID) {
		sendError(w, 403, "You are not assigned to this class and section")
		return
	}
	if subID > 0 && !teacherHasSubjectAccess(t.ID, cid, sid, subID, sesID) {
		sendError(w, 403, "You are not assigned to this course in this section")
		return
	}
	where := []string{"a.academic_session_id = ?", "a.class_id = ?", "a.section_id = ?"}
	args := []any{sesID, cid, sid}
	if subID > 0 {
		where = append(where, "a.subject_id = ?", "(h.teacher_id = ? OR a.teacher_id = ?)")
		args = append(args, subID, t.ID, t.ID)
	}
	rows, err := db.Query(`SELECT h.id, h.attendance_id, h.student_id, s.roll, s.name, a.attendance_date,
		COALESCE(h.attendance_session_id, 0), COALESCE(h.teacher_id, 0), h.edited_by_role, h.edited_by_label,
		h.previous_status, h.new_status, h.previous_method, h.new_method, h.remarks, h.edited_at
		FROM attendance_edit_history h
		JOIN attendance a ON a.id = h.attendance_id
		JOIN students s ON s.id = h.student_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY h.id DESC LIMIT 100`, args...)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []AttendanceEditHistoryDTO{}
	for rows.Next() {
		var h AttendanceEditHistoryDTO
		rows.Scan(&h.ID, &h.AttendanceID, &h.StudentID, &h.StudentRoll, &h.StudentName, &h.AttendanceDate,
			&h.AttendanceSessionID, &h.TeacherID, &h.EditedByRole, &h.EditedByLabel,
			&h.PreviousStatus, &h.NewStatus, &h.PreviousMethod, &h.NewMethod, &h.Remarks, &h.EditedAt)
		list = append(list, h)
	}
	sendJSON(w, 200, list)
}

// ===================== Teacher Examination Marks =====================

func teacherListExaminations(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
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

func teacherGetMarksSheet(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	sesID, _ := strconv.Atoi(r.URL.Query().Get("session_id"))
	if sesID <= 0 {
		sesID = activeSessionID()
	}
	cid, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	sid, _ := strconv.Atoi(r.URL.Query().Get("section_id"))
	subID, _ := strconv.Atoi(r.URL.Query().Get("subject_id"))
	examID, _ := strconv.Atoi(r.URL.Query().Get("examination_id"))

	if cid <= 0 || sid <= 0 || subID <= 0 || examID <= 0 {
		sendError(w, 400, "session_id, class_id, section_id, subject_id and examination_id are required")
		return
	}
	if !teacherHasSubjectAccess(t.ID, cid, sid, subID, sesID) {
		sendError(w, 403, "You are not assigned to teach this subject in this class and section")
		return
	}

	var exam ExaminationDTO
	if err := db.QueryRow(`SELECT e.id, e.name, e.exam_type, e.academic_session_id, ses.name, e.held, e.max_marks
		FROM examinations e JOIN academic_sessions ses ON ses.id = e.academic_session_id WHERE e.id = ?`, examID).
		Scan(&exam.ID, &exam.Name, &exam.ExamType, &exam.AcademicSessionID, &exam.SessionName, &exam.Held, &exam.MaxMarks); err != nil {
		sendError(w, 404, "Examination not found")
		return
	}
	if exam.AcademicSessionID != sesID {
		sendError(w, 400, "Selected examination does not belong to the selected academic session")
		return
	}

	type markRow struct {
		StudentID     int      `json:"student_id"`
		Roll          string   `json:"roll"`
		ClassRoll     int      `json:"class_roll"`
		Name          string   `json:"name"`
		ObtainedMarks *float64 `json:"obtained_marks"`
		Percentage    float64  `json:"percentage"`
		Grade         string   `json:"grade"`
		GradePoint    float64  `json:"grade_point"`
		Remarks       string   `json:"remarks"`
	}
	rows, err := db.Query(`SELECT s.id, s.roll, sca.class_roll, s.name, em.obtained_marks, COALESCE(em.percentage, 0), COALESCE(em.grade, ''), COALESCE(em.grade_point, 0), COALESCE(em.remarks, '')
		FROM student_class_assignments sca
		JOIN students s ON s.id = sca.student_id
		LEFT JOIN examination_marks em ON em.student_id = sca.student_id AND em.examination_id = ? AND em.subject_id = ?
		WHERE sca.academic_session_id = ? AND sca.class_id = ? AND sca.section_id = ?
		ORDER BY sca.class_roll`, examID, subID, sesID, cid, sid)
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer rows.Close()
	list := []markRow{}
	for rows.Next() {
		var mr markRow
		var obtained *float64
		rows.Scan(&mr.StudentID, &mr.Roll, &mr.ClassRoll, &mr.Name, &obtained, &mr.Percentage, &mr.Grade, &mr.GradePoint, &mr.Remarks)
		mr.ObtainedMarks = obtained
		list = append(list, mr)
	}
	sendJSON(w, 200, map[string]any{
		"examination":    exam,
		"can_edit_marks": settingEnabled("teacher_can_edit_marks", "1"),
		"students":       list,
	})
}

func teacherSaveMarks(w http.ResponseWriter, r *http.Request, t TeacherAccount) {
	var f struct {
		AcademicSessionID int `json:"academic_session_id"`
		ClassID           int `json:"class_id"`
		SectionID         int `json:"section_id"`
		SubjectID         int `json:"subject_id"`
		ExaminationID     int `json:"examination_id"`
		Marks             []struct {
			StudentID     int     `json:"student_id"`
			ObtainedMarks float64 `json:"obtained_marks"`
			Remarks       string  `json:"remarks"`
		} `json:"marks"`
	}
	if readJSON(r, &f) != nil || f.ClassID <= 0 || f.SectionID <= 0 || f.SubjectID <= 0 || f.ExaminationID <= 0 || len(f.Marks) == 0 {
		sendError(w, 400, "Session, class, section, subject, examination and marks are required")
		return
	}
	if f.AcademicSessionID <= 0 {
		f.AcademicSessionID = activeSessionID()
	}

	if !teacherHasSubjectAccess(t.ID, f.ClassID, f.SectionID, f.SubjectID, f.AcademicSessionID) {
		sendError(w, 403, "You are not authorized to enter marks for this class, section or subject")
		return
	}

	var examSessionID, maxMarks int
	if err := db.QueryRow("SELECT academic_session_id, max_marks FROM examinations WHERE id = ?", f.ExaminationID).Scan(&examSessionID, &maxMarks); err != nil {
		sendError(w, 404, "Examination not found")
		return
	}
	if examSessionID != f.AcademicSessionID {
		sendError(w, 400, "Examination does not belong to the selected academic session")
		return
	}

	canEdit := settingEnabled("teacher_can_edit_marks", "1")

	tx, err := db.Begin()
	if err != nil {
		sendError(w, 500, "Database error")
		return
	}
	defer tx.Rollback()

	for _, m := range f.Marks {
		if m.ObtainedMarks < 0 || m.ObtainedMarks > float64(maxMarks) {
			sendError(w, 400, fmt.Sprintf("Obtained marks must be between 0 and %d", maxMarks))
			return
		}
		var enrolled int
		if tx.QueryRow(`SELECT COUNT(*) FROM student_class_assignments
			WHERE student_id = ? AND class_id = ? AND section_id = ? AND academic_session_id = ?`,
			m.StudentID, f.ClassID, f.SectionID, f.AcademicSessionID).Scan(&enrolled) != nil || enrolled == 0 {
			sendError(w, 403, fmt.Sprintf("Student ID %d does not belong to this class and section", m.StudentID))
			return
		}

		if !canEdit {
			var existing int
			if tx.QueryRow("SELECT COUNT(*) FROM examination_marks WHERE examination_id = ? AND student_id = ? AND subject_id = ?",
				f.ExaminationID, m.StudentID, f.SubjectID).Scan(&existing) == nil && existing > 0 {
				sendError(w, 403, "Updating previously submitted marks is disabled by Admin")
				return
			}
		}

		pct, grade, pt := computeGradeFromMarks(m.ObtainedMarks, maxMarks)
		if _, err := tx.Exec(`INSERT INTO examination_marks
			(examination_id, student_id, class_id, section_id, subject_id, teacher_id, academic_session_id,
			obtained_marks, max_marks, percentage, grade, grade_point, remarks, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))
			ON CONFLICT (examination_id, student_id, subject_id) DO UPDATE SET
			obtained_marks = excluded.obtained_marks, max_marks = excluded.max_marks, percentage = excluded.percentage,
			grade = excluded.grade, grade_point = excluded.grade_point, remarks = excluded.remarks,
			teacher_id = excluded.teacher_id, updated_at = datetime('now')`,
			f.ExaminationID, m.StudentID, f.ClassID, f.SectionID, f.SubjectID, t.ID, f.AcademicSessionID,
			m.ObtainedMarks, maxMarks, pct, grade, pt, strings.TrimSpace(m.Remarks)); err != nil {
			sendError(w, 500, "Failed to save examination marks")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		sendError(w, 500, "Database error")
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "saved": len(f.Marks)})
}
