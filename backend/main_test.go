package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestServer(t *testing.T) (http.Handler, func()) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_school.db")
	db = openDatabase(dbPath, "../database")
	ensureAdmin()
	handler := newRouter("../frontend")
	return handler, func() {
		db.Close()
		db = nil
	}
}

func doReq(t *testing.T, h http.Handler, method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func loginAsAdmin(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	rr := doReq(t, h, "POST", "/api/login", map[string]string{
		"username": "admin",
		"password": "admin123",
	})
	if rr.Code != 200 {
		t.Fatalf("admin login failed: %d %s", rr.Code, rr.Body.String())
	}
	for _, c := range rr.Result().Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	t.Fatal("admin session cookie not returned")
	return nil
}

func loginAsTeacher(t *testing.T, h http.Handler, identifier, password string) *http.Cookie {
	t.Helper()
	rr := doReq(t, h, "POST", "/api/teacher/login", map[string]string{
		"identifier": identifier,
		"password":   password,
	})
	if rr.Code != 200 {
		t.Fatalf("teacher login failed (%s): %d %s", identifier, rr.Code, rr.Body.String())
	}
	for _, c := range rr.Result().Cookies() {
		if c.Name == teacherCookie {
			return c
		}
	}
	t.Fatal("teacher session cookie not returned")
	return nil
}

func loginAsStudent(t *testing.T, h http.Handler, roll, password string) *http.Cookie {
	t.Helper()
	rr := doReq(t, h, "POST", "/api/student/login", map[string]string{
		"roll":     roll,
		"password": password,
	})
	if rr.Code != 200 {
		t.Fatalf("student login failed (%s): %d %s", roll, rr.Code, rr.Body.String())
	}
	for _, c := range rr.Result().Cookies() {
		if c.Name == studentCookie {
			return c
		}
	}
	t.Fatal("student session cookie not returned")
	return nil
}

func decodeJSON(t *testing.T, rr *httptest.ResponseRecorder, into any) {
	t.Helper()
	if err := json.Unmarshal(rr.Body.Bytes(), into); err != nil {
		t.Fatalf("failed to decode JSON %s: %v", rr.Body.String(), err)
	}
}

func TestEndToEndTeacherSectionAttendanceAndMarks(t *testing.T) {
	h, cleanup := setupTestServer(t)
	defer cleanup()

	// 1. Public & existing endpoints still work
	rr := doReq(t, h, "GET", "/api/overview", nil)
	if rr.Code != 200 {
		t.Fatalf("overview failed: %d", rr.Code)
	}
	rr = doReq(t, h, "GET", "/api/results/060101", nil)
	if rr.Code != 200 {
		t.Fatalf("public result failed: %d %s", rr.Code, rr.Body.String())
	}

	// 2. Unauthorized requests are rejected
	if rr := doReq(t, h, "GET", "/api/admin/teachers", nil); rr.Code != 401 {
		t.Fatalf("expected 401 for unauthenticated admin endpoint, got %d", rr.Code)
	}
	if rr := doReq(t, h, "GET", "/api/teacher/me", nil); rr.Code != 401 {
		t.Fatalf("expected 401 for unauthenticated teacher endpoint, got %d", rr.Code)
	}
	if rr := doReq(t, h, "GET", "/api/student/attendance", nil); rr.Code != 401 {
		t.Fatalf("expected 401 for unauthenticated student endpoint, got %d", rr.Code)
	}

	// 3. Admin Login
	adminCookie := loginAsAdmin(t, h)

	// 4. Admin creates Teacher A and Teacher B (bcrypt hashed password + auto-generated Teacher ID)
	rr = doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Teacher Alpha",
		"designation":   "Senior Teacher",
		"subject":       "Mathematics",
		"qualification": "M.Sc in Mathematics",
		"email":         "alpha@tkni.example",
		"phone":         "01711111111",
		"password":      "alphaPass123",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create teacher A failed: %d %s", rr.Code, rr.Body.String())
	}
	var teacherA AdminTeacherView
	decodeJSON(t, rr, &teacherA)
	if !strings.HasPrefix(teacherA.TeacherCode, "TCH-") {
		t.Fatalf("expected auto-generated teacher_code TCH-..., got %q", teacherA.TeacherCode)
	}

	// Verify bcrypt hash is stored in DB (starts with $2a$ or $2b$)
	var storedHash string
	if err := db.QueryRow("SELECT password_hash FROM teachers WHERE id = ?", teacherA.ID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(storedHash, "$2") || storedHash == "alphaPass123" {
		t.Fatalf("expected bcrypt hash in DB, got %q", storedHash)
	}

	rr = doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Teacher Beta",
		"designation":   "Assistant Teacher",
		"subject":       "Mathematics",
		"qualification": "B.Sc",
		"email":         "beta@tkni.example",
		"password":      "betaPass123",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create teacher B failed: %d %s", rr.Code, rr.Body.String())
	}
	var teacherB AdminTeacherView
	decodeJSON(t, rr, &teacherB)

	// 5. Admin inspects classes, sections, subjects, sessions; adds Section C to Class 6
	rr = doReq(t, h, "GET", "/api/admin/sessions", nil, adminCookie)
	var sessions []AcademicSession
	decodeJSON(t, rr, &sessions)
	if len(sessions) == 0 {
		t.Fatal("expected seeded academic session")
	}
	activeSesID := sessions[0].ID

	rr = doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie)
	var classes []ClassDTO
	decodeJSON(t, rr, &classes)
	var class6 ClassDTO
	for _, c := range classes {
		if c.Code == 6 {
			class6 = c
		}
	}
	if class6.ID == 0 || len(class6.Sections) < 2 {
		t.Fatalf("expected Class 6 with Section A and Section B, got %+v", class6)
	}
	secA := class6.Sections[0]
	secB := class6.Sections[1]

	// Add Section C to Class 6 and verify
	rr = doReq(t, h, "POST", "/api/admin/sections", map[string]any{
		"class_id": class6.ID,
		"name":     "Section C",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("add Section C failed: %d %s", rr.Code, rr.Body.String())
	}
	var secC SectionDTO
	decodeJSON(t, rr, &secC)

	// Rename Section C -> Section C (Meghna)
	rr = doReq(t, h, "PUT", "/api/admin/sections/"+itoa(secC.ID), map[string]string{"name": "Section C (Meghna)"}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("rename section failed: %d %s", rr.Code, rr.Body.String())
	}

	// Get Mathematics and English subject IDs
	rr = doReq(t, h, "GET", "/api/admin/subjects", nil, adminCookie)
	var subjects []SubjectDTO
	decodeJSON(t, rr, &subjects)
	var mathID, englishID int
	for _, s := range subjects {
		if s.Name == "Mathematics" {
			mathID = s.ID
		}
		if s.Name == "English" {
			englishID = s.ID
		}
	}
	if mathID == 0 || englishID == 0 {
		t.Fatal("expected Mathematics and English subjects")
	}

	// 6. Admin assigns:
	//    Teacher A -> Class 6, Section A, Mathematics
	//    Teacher B -> Class 6, Section B, Mathematics
	rr = doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id":          teacherA.ID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"academic_session_id": activeSesID,
		"is_class_teacher":    true,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("assign Teacher A failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id":          teacherB.ID,
		"class_id":            class6.ID,
		"section_id":          secB.ID,
		"subject_id":          mathID,
		"academic_session_id": activeSesID,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("assign Teacher B failed: %d %s", rr.Code, rr.Body.String())
	}

	// 7. Teacher A logs in
	cookieA := loginAsTeacher(t, h, teacherA.TeacherCode, "alphaPass123")
	cookieB := loginAsTeacher(t, h, teacherB.TeacherCode, "betaPass123")

	// Teacher A gets ONLY Section A students
	rr = doReq(t, h, "GET", "/api/teacher/students?session_id="+itoa(activeSesID)+"&class_id="+itoa(class6.ID)+"&section_id="+itoa(secA.ID), nil, cookieA)
	if rr.Code != 200 {
		t.Fatalf("teacher A list section A students failed: %d %s", rr.Code, rr.Body.String())
	}
	var secAStudents []Student
	decodeJSON(t, rr, &secAStudents)
	if len(secAStudents) != 5 {
		t.Fatalf("expected 5 students in Class 6 Section A, got %d", len(secAStudents))
	}
	for _, st := range secAStudents {
		if st.SectionID != secA.ID {
			t.Fatalf("section leak: got student %s in section %d instead of %d", st.Roll, st.SectionID, secA.ID)
		}
	}

	// Teacher A is FORBIDDEN from accessing Section B students or taking Section B attendance
	rr = doReq(t, h, "GET", "/api/teacher/students?session_id="+itoa(activeSesID)+"&class_id="+itoa(class6.ID)+"&section_id="+itoa(secB.ID), nil, cookieA)
	if rr.Code != 403 {
		t.Fatalf("expected 403 when Teacher A accesses Section B students, got %d", rr.Code)
	}

	// Get Section B students (using Teacher B) so we can test cross-section tampering
	rr = doReq(t, h, "GET", "/api/teacher/students?session_id="+itoa(activeSesID)+"&class_id="+itoa(class6.ID)+"&section_id="+itoa(secB.ID), nil, cookieB)
	var secBStudents []Student
	decodeJSON(t, rr, &secBStudents)
	if len(secBStudents) != 5 {
		t.Fatalf("expected 5 students in Class 6 Section B, got %d", len(secBStudents))
	}

	// Spoofing check: Teacher A tries to include a Section B student ID inside a Section A attendance POST -> must fail 403!
	rr = doReq(t, h, "POST", "/api/teacher/attendance", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"attendance_date":     "2026-12-07",
		"records": []map[string]any{
			{"student_id": secBStudents[0].ID, "status": "Present"},
		},
	}, cookieA)
	if rr.Code != 403 {
		t.Fatalf("expected 403 when Teacher A submits attendance for Section B student, got %d %s", rr.Code, rr.Body.String())
	}

	// 8. Teacher A takes Section A attendance (student 0 Present, student 1 Absent, rest Late/Leave/Present)
	attRecordsA := []map[string]any{
		{"student_id": secAStudents[0].ID, "status": "Present", "remarks": "On time"},
		{"student_id": secAStudents[1].ID, "status": "Absent", "remarks": "Sick"},
		{"student_id": secAStudents[2].ID, "status": "Late"},
		{"student_id": secAStudents[3].ID, "status": "Leave"},
		{"student_id": secAStudents[4].ID, "status": "Present"},
	}
	rr = doReq(t, h, "POST", "/api/teacher/attendance", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"attendance_date":     "2026-12-07",
		"records":             attRecordsA,
	}, cookieA)
	if rr.Code != 200 {
		t.Fatalf("teacher A submit attendance failed: %d %s", rr.Code, rr.Body.String())
	}

	// Duplicate attendance submission for same date & session must be rejected (409 Conflict)
	rr = doReq(t, h, "POST", "/api/teacher/attendance", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"attendance_date":     "2026-12-07",
		"records":             attRecordsA,
	}, cookieA)
	if rr.Code != 409 {
		t.Fatalf("expected 409 on duplicate attendance, got %d %s", rr.Code, rr.Body.String())
	}

	// When Admin explicitly sets teacher_can_edit_attendance to false, editing submitted attendance -> 403
	rr = doReq(t, h, "PUT", "/api/admin/settings/attendance", map[string]bool{
		"teacher_can_edit_attendance": false,
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin disable attendance edit setting failed: %d", rr.Code)
	}
	rr = doReq(t, h, "PUT", "/api/teacher/attendance", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"attendance_date":     "2026-12-07",
		"records": []map[string]any{
			{"student_id": secAStudents[1].ID, "status": "Present"},
		},
	}, cookieA)
	if rr.Code != 403 {
		t.Fatalf("expected 403 when editing attendance without Admin permission, got %d", rr.Code)
	}

	// Admin grants permission to edit attendance -> Teacher A can now update
	rr = doReq(t, h, "PUT", "/api/admin/settings/attendance", map[string]bool{
		"teacher_can_edit_attendance": true,
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin update attendance setting failed: %d", rr.Code)
	}
	rr = doReq(t, h, "PUT", "/api/teacher/attendance", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"attendance_date":     "2026-12-07",
		"records": []map[string]any{
			{"student_id": secAStudents[1].ID, "status": "Late", "remarks": "Updated"},
		},
	}, cookieA)
	if rr.Code != 200 {
		t.Fatalf("expected 200 when editing attendance with Admin permission, got %d %s", rr.Code, rr.Body.String())
	}

	// 9. Verify Student Attendance Visibility & Section Isolation
	// Student 1 (Class 6 Section A, roll 060101) logs in
	stu1Cookie := loginAsStudent(t, h, secAStudents[0].Roll, secAStudents[0].Roll)
	rr = doReq(t, h, "GET", "/api/student/attendance", nil, stu1Cookie)
	if rr.Code != 200 {
		t.Fatalf("student 1 attendance failed: %d %s", rr.Code, rr.Body.String())
	}
	var stu1Att struct {
		StudentID int                    `json:"student_id"`
		SectionID int                    `json:"section_id"`
		Summary   StudentAttendanceSummary `json:"summary"`
		Records   []AttendanceRecordDTO  `json:"records"`
	}
	decodeJSON(t, rr, &stu1Att)
	if len(stu1Att.Records) != 1 || stu1Att.Records[0].Status != "Present" || stu1Att.Records[0].SectionID != secA.ID {
		t.Fatalf("expected 1 Present Section A record for student 1, got %+v", stu1Att)
	}
	if stu1Att.Summary.TotalClasses != 1 || stu1Att.Summary.TotalPresent != 1 || stu1Att.Summary.AttendancePercentage != 100 {
		t.Fatalf("unexpected student 1 attendance summary: %+v", stu1Att.Summary)
	}

	// Student 2 (Class 6 Section B, roll 060201) logs in -> MUST NOT see Section A attendance!
	stu2Cookie := loginAsStudent(t, h, secBStudents[0].Roll, secBStudents[0].Roll)
	rr = doReq(t, h, "GET", "/api/student/attendance", nil, stu2Cookie)
	if rr.Code != 200 {
		t.Fatalf("student 2 attendance failed: %d", rr.Code)
	}
	var stu2Att struct {
		Records []AttendanceRecordDTO `json:"records"`
	}
	decodeJSON(t, rr, &stu2Att)
	if len(stu2Att.Records) != 0 {
		t.Fatalf("SECTION ISOLATION VIOLATION: Section B student saw %d records before Section B attendance was taken!", len(stu2Att.Records))
	}

	// Student 1 cannot access teacher or admin APIs
	if rr := doReq(t, h, "POST", "/api/teacher/attendance", map[string]any{}, stu1Cookie); rr.Code != 401 {
		t.Fatalf("expected 401 for student hitting teacher endpoint, got %d", rr.Code)
	}

	// Teacher B takes attendance for Section B
	attRecordsB := []map[string]any{
		{"student_id": secBStudents[0].ID, "status": "Absent"},
		{"student_id": secBStudents[1].ID, "status": "Present"},
	}
	rr = doReq(t, h, "POST", "/api/teacher/attendance", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secB.ID,
		"attendance_date":     "2026-12-07",
		"records":             attRecordsB,
	}, cookieB)
	if rr.Code != 200 {
		t.Fatalf("teacher B submit attendance failed: %d %s", rr.Code, rr.Body.String())
	}

	// Student 2 now sees only their own Section B Absent record
	rr = doReq(t, h, "GET", "/api/student/attendance", nil, stu2Cookie)
	decodeJSON(t, rr, &stu2Att)
	if len(stu2Att.Records) != 1 || stu2Att.Records[0].SectionID != secB.ID || stu2Att.Records[0].Status != "Absent" {
		t.Fatalf("expected 1 Absent Section B record for student 2, got %+v", stu2Att.Records)
	}

	// 10. Examination Marks Management & Authorization
	rr = doReq(t, h, "GET", "/api/teacher/examinations?session_id="+itoa(activeSesID), nil, cookieA)
	var examsList []ExaminationDTO
	decodeJSON(t, rr, &examsList)
	if len(examsList) == 0 {
		t.Fatal("expected default examinations")
	}
	var classTest ExaminationDTO
	for _, ex := range examsList {
		if ex.ExamType == "Class Test" {
			classTest = ex
		}
	}

	// Teacher A tries to enter marks > max_marks -> 400
	rr = doReq(t, h, "POST", "/api/teacher/marks", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"examination_id":      classTest.ID,
		"marks": []map[string]any{
			{"student_id": secAStudents[0].ID, "obtained_marks": classTest.MaxMarks + 5},
		},
	}, cookieA)
	if rr.Code != 400 {
		t.Fatalf("expected 400 for marks exceeding max_marks, got %d", rr.Code)
	}

	// Teacher A tries to enter marks for unassigned subject (English) -> 403
	rr = doReq(t, h, "POST", "/api/teacher/marks", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          englishID,
		"examination_id":      classTest.ID,
		"marks": []map[string]any{
			{"student_id": secAStudents[0].ID, "obtained_marks": 18},
		},
	}, cookieA)
	if rr.Code != 403 {
		t.Fatalf("expected 403 for unassigned subject marks, got %d", rr.Code)
	}

	// Teacher A enters valid marks for assigned Class 6, Section A, Mathematics
	rr = doReq(t, h, "POST", "/api/teacher/marks", map[string]any{
		"academic_session_id": activeSesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"examination_id":      classTest.ID,
		"marks": []map[string]any{
			{"student_id": secAStudents[0].ID, "obtained_marks": 18, "remarks": "Very good"},
		},
	}, cookieA)
	if rr.Code != 200 {
		t.Fatalf("teacher A save marks failed: %d %s", rr.Code, rr.Body.String())
	}

	// Student 1 sees their examination mark (18/20 = 90% -> A+)
	rr = doReq(t, h, "GET", "/api/student/results", nil, stu1Cookie)
	if rr.Code != 200 {
		t.Fatalf("student 1 results failed: %d", rr.Code)
	}
	var stu1Res struct {
		ExaminationMarks []ExaminationMarkDTO `json:"examination_marks"`
	}
	decodeJSON(t, rr, &stu1Res)
	if len(stu1Res.ExaminationMarks) != 1 || stu1Res.ExaminationMarks[0].Grade != "A+" {
		t.Fatalf("expected A+ mark for student 1, got %+v", stu1Res.ExaminationMarks)
	}

	// Student 2 does NOT see Student 1's mark
	rr = doReq(t, h, "GET", "/api/student/results", nil, stu2Cookie)
	var stu2Res struct {
		ExaminationMarks []ExaminationMarkDTO `json:"examination_marks"`
	}
	decodeJSON(t, rr, &stu2Res)
	if len(stu2Res.ExaminationMarks) != 0 {
		t.Fatalf("expected 0 marks for student 2, got %d", len(stu2Res.ExaminationMarks))
	}

	// 11. Admin Attendance Reports & Examination Marks view
	rr = doReq(t, h, "GET", "/api/admin/attendance/reports?session_id="+itoa(activeSesID), nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin attendance reports failed: %d", rr.Code)
	}
	rr = doReq(t, h, "GET", "/api/admin/examination-marks?session_id="+itoa(activeSesID), nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin examination marks failed: %d", rr.Code)
	}

	// 12. Teacher Deactivation, Password Reset, and Safe Deletion
	rr = doReq(t, h, "PUT", "/api/admin/teachers/"+itoa(teacherA.ID)+"/status", map[string]bool{"is_active": false}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("deactivate teacher failed: %d", rr.Code)
	}
	// Deactivated teacher's existing session is rejected
	if rr := doReq(t, h, "GET", "/api/teacher/me", nil, cookieA); rr.Code != 401 {
		t.Fatalf("expected 401 for deactivated teacher session, got %d", rr.Code)
	}
	// Deactivated teacher cannot log in
	if rr := doReq(t, h, "POST", "/api/teacher/login", map[string]string{
		"identifier": teacherA.TeacherCode, "password": "alphaPass123",
	}); rr.Code != 403 {
		t.Fatalf("expected 403 for deactivated teacher login, got %d", rr.Code)
	}

	// Reactivate and reset password
	doReq(t, h, "PUT", "/api/admin/teachers/"+itoa(teacherA.ID)+"/status", map[string]bool{"is_active": true}, adminCookie)
	rr = doReq(t, h, "POST", "/api/admin/teachers/"+itoa(teacherA.ID)+"/reset-password", map[string]string{"password": "newReset999"}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("reset password failed: %d", rr.Code)
	}
	_ = loginAsTeacher(t, h, teacherA.TeacherCode, "newReset999")

	// Delete teacher A -> historical attendance for student 1 is still intact!
	rr = doReq(t, h, "DELETE", "/api/admin/teachers/"+itoa(teacherA.ID), nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("delete teacher failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, h, "GET", "/api/student/attendance", nil, stu1Cookie)
	decodeJSON(t, rr, &stu1Att)
	if len(stu1Att.Records) != 1 {
		t.Fatalf("expected historical attendance to be preserved after teacher deletion, got %d records", len(stu1Att.Records))
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestStudentCRUDPromotionAndLegacyUpgrade(t *testing.T) {
	h, cleanup := setupTestServer(t)
	defer cleanup()

	adminCookie := loginAsAdmin(t, h)

	// Dashboard & exams work
	if rr := doReq(t, h, "GET", "/api/dashboard", nil, adminCookie); rr.Code != 200 {
		t.Fatalf("dashboard failed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doReq(t, h, "GET", "/api/exams", nil, adminCookie); rr.Code != 200 {
		t.Fatalf("exams failed: %d", rr.Code)
	}

	// Find Class 6 & add Section C
	rr := doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie)
	var classes []ClassDTO
	decodeJSON(t, rr, &classes)
	var class6, class7 ClassDTO
	for _, c := range classes {
		if c.Code == 6 {
			class6 = c
		}
		if c.Code == 7 {
			class7 = c
		}
	}
	rr = doReq(t, h, "POST", "/api/admin/sections", map[string]any{
		"class_id": class6.ID,
		"name":     "Section C",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("add Section C failed: %d %s", rr.Code, rr.Body.String())
	}
	var secC SectionDTO
	decodeJSON(t, rr, &secC)

	// Add a student directly into Class 6 Section C (would have failed old CHECK section IN (1, 2))
	rr = doReq(t, h, "POST", "/api/students", map[string]any{
		"name":       "Section C Student",
		"class_id":   class6.ID,
		"section_id": secC.ID,
		"class_roll": 1,
		"gender":     "Male",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create student in Section C failed: %d %s", rr.Code, rr.Body.String())
	}
	var stuC Student
	decodeJSON(t, rr, &stuC)
	if stuC.Roll != "060301" {
		t.Fatalf("expected roll 060301, got %s", stuC.Roll)
	}

	// Legacy marks save works
	rr = doReq(t, h, "PUT", "/api/students/"+stuC.Roll+"/marks", map[string]any{
		"exam_id": 1,
		"marks":   map[string]int{"Bangla": 85, "English": 78, "Mathematics": 90},
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("legacy saveMarks failed: %d %s", rr.Code, rr.Body.String())
	}

	// Create 2027-2028 session (inactive) and promote Section C student into Class 7 Section A
	rr = doReq(t, h, "POST", "/api/admin/sessions", map[string]any{
		"name":      "2027-2028",
		"is_active": false,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create 2027-2028 session failed: %d %s", rr.Code, rr.Body.String())
	}
	var ses2027 AcademicSession
	decodeJSON(t, rr, &ses2027)

	rr = doReq(t, h, "POST", "/api/admin/students/promote", map[string]any{
		"to_session_id": ses2027.ID,
		"to_class_id":   class7.ID,
		"to_section_id": class7.Sections[0].ID,
		"student_ids":   []int{stuC.ID},
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("promote student failed: %d %s", rr.Code, rr.Body.String())
	}
	var promoRes struct {
		OK       bool `json:"ok"`
		Promoted int  `json:"promoted"`
	}
	decodeJSON(t, rr, &promoRes)
	if !promoRes.OK || promoRes.Promoted != 1 {
		t.Fatalf("unexpected promotion result: %+v", promoRes)
	}

	// Delete Section C student works
	rr = doReq(t, h, "DELETE", "/api/students/"+stuC.Roll, nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("delete student failed: %d %s", rr.Code, rr.Body.String())
	}

	// Verify all frontend pages and scripts are served cleanly
	for _, asset := range []string{
		"/", "/login.html", "/admin.html", "/teacher.html", "/student.html",
		"/js/common.js", "/js/admin.js", "/js/teacher.js", "/js/student.js", "/js/face-biometrics.js",
		"/css/site.css", "/css/portal.css",
	} {
		rr = doReq(t, h, "GET", asset, nil)
		if rr.Code != 200 {
			t.Fatalf("expected 200 for %s, got %d", asset, rr.Code)
		}
	}
}

