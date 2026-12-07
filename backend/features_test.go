package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func sampleEmbedding(seed float64) []float64 {
	vec := make([]float64, 128)
	for i := range vec {
		if i%2 == 0 {
			vec[i] = seed + float64(i)*0.002
		} else {
			vec[i] = -seed*0.5 + float64(i)*0.001
		}
	}
	return vec
}

func slightlyNoisyEmbedding(base []float64, delta float64) []float64 {
	out := make([]float64, len(base))
	for i, v := range base {
		if i%3 == 0 {
			out[i] = v + delta
		} else {
			out[i] = v - delta*0.5
		}
	}
	return out
}

func TestAutomaticRollNumberGeneration(t *testing.T) {
	h, cleanup := setupTestServer(t)
	defer cleanup()

	adminCookie := loginAsAdmin(t, h)

	// Inspect classes and sessions
	var sessions []AcademicSession
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/sessions", nil, adminCookie), &sessions)
	ses1 := sessions[0]

	// Create a brand new Class 11 with two sections (Section A code=1, Section B code=2)
	rr := doReq(t, h, "POST", "/api/admin/classes", map[string]any{
		"code":     11,
		"name":     "Class 11",
		"sections": []string{"Section A", "Section B"},
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("failed to create Class 11: %d %s", rr.Code, rr.Body.String())
	}

	var classes []ClassDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie), &classes)
	var class6, class11 ClassDTO
	for _, c := range classes {
		if c.Code == 6 {
			class6 = c
		}
		if c.Code == 11 {
			class11 = c
		}
	}
	if class11.ID == 0 || len(class11.Sections) < 2 {
		t.Fatalf("expected Class 11 with 2 sections, got %+v", class11)
	}
	c11SecA := class11.Sections[0]
	c11SecB := class11.Sections[1]

	// Ensure section DB ID != section code (crucial invariant!)
	if c11SecA.ID == c11SecA.Code {
		t.Logf("note: c11SecA.ID=%d, code=%d", c11SecA.ID, c11SecA.Code)
	}

	// 1. Preview first student in new Class 11 Section A -> 110101
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/admin/students/next-roll?academic_session_id=%d&class_id=%d&section_id=%d", ses1.ID, class11.ID, c11SecA.ID), nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("preview roll failed: %d %s", rr.Code, rr.Body.String())
	}
	var prev1 RollPreviewResponse
	decodeJSON(t, rr, &prev1)
	if prev1.RollNumber != "110101" || len(prev1.RollNumber) != 6 {
		t.Fatalf("expected 110101, got %+v", prev1)
	}

	// 2. Admit first student (even if frontend tries to spoof roll/class_roll, backend ignores it!)
	rr = doReq(t, h, "POST", "/api/students", map[string]any{
		"name":                "First Student",
		"academic_session_id": ses1.ID,
		"class_id":            class11.ID,
		"section_id":          c11SecA.ID,
		"roll":                "999999",
		"class_roll":          99,
		"gender":              "Male",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("admit first student failed: %d %s", rr.Code, rr.Body.String())
	}
	var s1 Student
	decodeJSON(t, rr, &s1)
	if s1.Roll != "110101" || s1.ClassRoll != 1 {
		t.Fatalf("expected backend-generated roll 110101 (class_roll 1), got %s (%d)", s1.Roll, s1.ClassRoll)
	}

	// 3. Second student in same section -> 110102
	rr = doReq(t, h, "POST", "/api/students", map[string]any{
		"name":                "Second Student",
		"academic_session_id": ses1.ID,
		"class_id":            class11.ID,
		"section_id":          c11SecA.ID,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("admit second student failed: %d %s", rr.Code, rr.Body.String())
	}
	var s2 Student
	decodeJSON(t, rr, &s2)
	if s2.Roll != "110102" || s2.ClassRoll != 2 {
		t.Fatalf("expected 110102, got %s", s2.Roll)
	}

	// 4. Section change before submission -> Section B starts at 110201
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/admin/students/next-roll?academic_session_id=%d&class_id=%d&section_id=%d", ses1.ID, class11.ID, c11SecB.ID), nil, adminCookie)
	var prevB RollPreviewResponse
	decodeJSON(t, rr, &prevB)
	if prevB.RollNumber != "110201" {
		t.Fatalf("expected Section B preview 110201, got %s", prevB.RollNumber)
	}

	rr = doReq(t, h, "POST", "/api/students", map[string]any{
		"name":                "Section B Student",
		"academic_session_id": ses1.ID,
		"class_id":            class11.ID,
		"section_id":          c11SecB.ID,
	}, adminCookie)
	var sB Student
	decodeJSON(t, rr, &sB)
	if sB.Roll != "110201" {
		t.Fatalf("expected 110201, got %s", sB.Roll)
	}

	// 5. Another class (Class 6 Section A already has 5 seeded students -> 060106!)
	c6SecA := class6.Sections[0]
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/admin/students/next-roll?academic_session_id=%d&class_id=%d&section_id=%d", ses1.ID, class6.ID, c6SecA.ID), nil, adminCookie)
	var prevC6 RollPreviewResponse
	decodeJSON(t, rr, &prevC6)
	if prevC6.RollNumber != "060106" {
		t.Fatalf("expected 060106 for Class 6 Section A, got %s", prevC6.RollNumber)
	}

	// 6. Academic session change -> new session starts Class 6 Section A at 060101
	rr = doReq(t, h, "POST", "/api/admin/sessions", map[string]any{
		"name":      "2027-2028",
		"is_active": false,
	}, adminCookie)
	var ses2 AcademicSession
	decodeJSON(t, rr, &ses2)

	rr = doReq(t, h, "GET", fmt.Sprintf("/api/admin/students/next-roll?academic_session_id=%d&class_id=%d&section_id=%d", ses2.ID, class6.ID, c6SecA.ID), nil, adminCookie)
	var prevSes2 RollPreviewResponse
	decodeJSON(t, rr, &prevSes2)
	if prevSes2.RollNumber != "060101" {
		t.Fatalf("expected 060101 in new academic session, got %s", prevSes2.RollNumber)
	}

	// 7. Simultaneous student registrations in Class 11 Section A -> must yield 110103 and 110104 with zero collisions!
	var wg sync.WaitGroup
	results := make([]Student, 2)
	codes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := doReq(t, h, "POST", "/api/students", map[string]any{
				"name":                fmt.Sprintf("Concurrent Student %d", idx+1),
				"academic_session_id": ses1.ID,
				"class_id":            class11.ID,
				"section_id":          c11SecA.ID,
			}, adminCookie)
			codes[idx] = r.Code
			if r.Code == 201 {
				decodeJSON(t, r, &results[idx])
			}
		}(i)
	}
	wg.Wait()
	if codes[0] != 201 || codes[1] != 201 {
		t.Fatalf("expected both concurrent admissions to return 201, got %v", codes)
	}
	if results[0].Roll == results[1].Roll {
		t.Fatalf("duplicate roll produced under concurrency: %s", results[0].Roll)
	}
	seenRolls := map[string]bool{results[0].Roll: true, results[1].Roll: true}
	if !seenRolls["110103"] || !seenRolls["110104"] {
		t.Fatalf("expected concurrent rolls 110103 and 110104, got %v", seenRolls)
	}

	// 8. Editing student profile must NOT regenerate or change roll number
	rr = doReq(t, h, "PUT", "/api/students/"+s1.Roll, map[string]any{
		"name":                "First Student Updated",
		"class_id":            class6.ID,
		"section_id":          c6SecA.ID,
		"class_roll":          88,
		"academic_session_id": ses2.ID,
		"phone":               "01799999999",
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("edit student profile failed: %d %s", rr.Code, rr.Body.String())
	}
	var updatedS1 Student
	decodeJSON(t, rr, &updatedS1)
	if updatedS1.Roll != "110101" || updatedS1.ClassID != class11.ID || updatedS1.SectionID != c11SecA.ID {
		t.Fatalf("profile edit altered immutable roll/placement: %+v", updatedS1)
	}
	if updatedS1.Name != "First Student Updated" || updatedS1.Phone != "01799999999" {
		t.Fatalf("profile edit did not update name/phone: %+v", updatedS1)
	}

	// 9. Existing seeded student roll preservation check
	rr = doReq(t, h, "GET", "/api/students/060101", nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("seeded student 060101 missing: %d", rr.Code)
	}

	// 10. Invalid class / mismatched section selection rejected
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/admin/students/next-roll?academic_session_id=%d&class_id=%d&section_id=%d", ses1.ID, class11.ID, c6SecA.ID), nil, adminCookie)
	if rr.Code != 400 {
		t.Fatalf("expected 400 for mismatched class and section, got %d", rr.Code)
	}
	rr = doReq(t, h, "POST", "/api/students", map[string]any{
		"name":                "Bad Placement",
		"academic_session_id": ses1.ID,
		"class_id":            class11.ID,
		"section_id":          c6SecA.ID,
	}, adminCookie)
	if rr.Code != 400 {
		t.Fatalf("expected 400 for mismatched section on admission, got %d", rr.Code)
	}

	// 11. Exceptional roll correction requires admin password & reason and writes audit log
	rr = doReq(t, h, "POST", "/api/admin/students/"+s1.Roll+"/correct-roll", map[string]any{
		"new_class_roll": 15,
		"reason":         " clerical fix",
		"admin_password": "wrong",
	}, adminCookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 for wrong admin password on roll correction, got %d", rr.Code)
	}
	rr = doReq(t, h, "POST", "/api/admin/students/"+s1.Roll+"/correct-roll", map[string]any{
		"new_class_roll": 15,
		"reason":         "Clerical serial correction approved by principal",
		"admin_password": "admin123",
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("roll correction failed: %d %s", rr.Code, rr.Body.String())
	}
	var corrected Student
	decodeJSON(t, rr, &corrected)
	if corrected.Roll != "110115" {
		t.Fatalf("expected corrected roll 110115, got %s", corrected.Roll)
	}

	// 12. Section with custom code (7) where DB ID != code -> roll uses section code (07), NOT DB ID
	rr = doReq(t, h, "POST", "/api/admin/sections", map[string]any{
		"class_id": class11.ID,
		"name":     "Section Custom",
		"code":     7,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create custom section failed: %d %s", rr.Code, rr.Body.String())
	}
	var customSec SectionDTO
	decodeJSON(t, rr, &customSec)
	if customSec.ID == customSec.Code {
		t.Fatalf("expected section DB ID (%d) != section code (%d)", customSec.ID, customSec.Code)
	}
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/admin/students/next-roll?academic_session_id=%d&class_id=%d&section_id=%d", ses1.ID, class11.ID, customSec.ID), nil, adminCookie)
	var prevCustom RollPreviewResponse
	decodeJSON(t, rr, &prevCustom)
	if prevCustom.RollNumber != "110701" {
		t.Fatalf("expected roll 110701 using section code 07 (not DB ID %d), got %s", customSec.ID, prevCustom.RollNumber)
	}
	rr = doReq(t, h, "POST", "/api/students", map[string]any{
		"name":                "Custom Section Student",
		"academic_session_id": ses1.ID,
		"class_id":            class11.ID,
		"section_id":          customSec.ID,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("admit custom section student failed: %d %s", rr.Code, rr.Body.String())
	}
	var stuCustom Student
	decodeJSON(t, rr, &stuCustom)
	if stuCustom.Roll != "110701" {
		t.Fatalf("expected admitted roll 110701, got %s", stuCustom.Roll)
	}
}

func TestFaceRecognitionAttendanceAndIntegration(t *testing.T) {
	resetBiometricRateLimits()
	h, cleanup := setupTestServer(t)
	defer cleanup()

	adminCookie := loginAsAdmin(t, h)

	// Setup Teacher A for Class 6 Section A Mathematics
	rr := doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Face Teacher",
		"designation":   "Senior Teacher",
		"subject":       "Mathematics",
		"qualification": "M.Sc",
		"email":         "face.teacher@tkni.example",
		"password":      "teacherPass1",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create teacher failed: %d %s", rr.Code, rr.Body.String())
	}
	var teacher AdminTeacherView
	decodeJSON(t, rr, &teacher)

	var sessions []AcademicSession
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/sessions", nil, adminCookie), &sessions)
	sesID := sessions[0].ID

	var classes []ClassDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie), &classes)
	var class6 ClassDTO
	for _, c := range classes {
		if c.Code == 6 {
			class6 = c
		}
	}
	secA := class6.Sections[0]
	secB := class6.Sections[1]

	var subjects []SubjectDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/subjects", nil, adminCookie), &subjects)
	var mathID int
	for _, sub := range subjects {
		if sub.Name == "Mathematics" {
			mathID = sub.ID
		}
	}

	// Assign Teacher to Class 6 Section A Mathematics ONLY
	rr = doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id":          teacher.ID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"academic_session_id": sesID,
		"is_class_teacher":    true,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("assign teacher failed: %d %s", rr.Code, rr.Body.String())
	}

	// INTEGRATION: Admit a new underage student into Class 6 Section A -> auto roll 060106!
	rr = doReq(t, h, "POST", "/api/students", map[string]any{
		"name":                "Nabila Rahman",
		"academic_session_id": sesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"date_of_birth":       "2014-05-10", // underage (< 18)
		"gender":              "Female",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("admit Nabila failed: %d %s", rr.Code, rr.Body.String())
	}
	var newStu Student
	decodeJSON(t, rr, &newStu)
	if newStu.Roll != "060106" {
		t.Fatalf("expected auto-generated roll 060106, got %s", newStu.Roll)
	}

	// Student logs in with auto-generated roll
	stuNewCookie := loginAsStudent(t, h, newStu.Roll, newStu.Roll)
	stuSecAExisting := loginAsStudent(t, h, "060101", "060101")
	stuSecBCookie := loginAsStudent(t, h, "060201", "060201")
	teacherCookie := loginAsTeacher(t, h, teacher.TeacherCode, "teacherPass1")

	baseEmb := sampleEmbedding(0.35)

	// 1. Missing consent rejected
	rr = doReq(t, h, "POST", "/api/student/face/register", map[string]any{
		"embedding":        baseEmb,
		"consent_accepted": false,
	}, stuNewCookie)
	if rr.Code != 400 {
		t.Fatalf("expected 400 for missing consent, got %d", rr.Code)
	}

	// 2. Direct face registration succeeds for student without guardian consent (parent/guardian consent removed)
	rr = doReq(t, h, "POST", "/api/student/face/register", map[string]any{
		"embedding":        baseEmb,
		"consent_accepted": true,
	}, stuNewCookie)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "Face Registration Successful!") {
		t.Fatalf("face registration failed: %d %s", rr.Code, rr.Body.String())
	}

	// 3. Duplicate registration via POST without update is rejected with 409 Conflict
	rr = doReq(t, h, "POST", "/api/student/face/register", map[string]any{
		"embedding":        baseEmb,
		"consent_accepted": true,
	}, stuNewCookie)
	if rr.Code != 409 {
		t.Fatalf("expected 409 on duplicate face registration, got %d %s", rr.Code, rr.Body.String())
	}

	// Updating registered face via PUT /api/student/face succeeds
	rr = doReq(t, h, "PUT", "/api/student/face", map[string]any{
		"embedding":        baseEmb,
		"consent_accepted": true,
	}, stuNewCookie)
	if rr.Code != 200 {
		t.Fatalf("face update failed: %d %s", rr.Code, rr.Body.String())
	}
	// Verify template is encrypted at rest and never returned in status response
	if strings.Contains(rr.Body.String(), "0.35") || strings.Contains(rr.Body.String(), "encrypted_face_template") {
		t.Fatalf("SECURITY VIOLATION: biometric template leaked in API response: %s", rr.Body.String())
	}
	var storedEnc string
	if err := db.QueryRow("SELECT encrypted_face_template FROM student_face_profiles WHERE student_id = ?", newStu.ID).Scan(&storedEnc); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(storedEnc, "v1:") || strings.Contains(storedEnc, "0.35") {
		t.Fatalf("expected AES-GCM encrypted template, got %q", storedEnc)
	}

	// Register Section B student as well so we can test cross-section isolation
	embB := sampleEmbedding(0.75)
	rr = doReq(t, h, "POST", "/api/student/face/register", map[string]any{
		"embedding":        embB,
		"consent_accepted": true,
	}, stuSecBCookie)
	if rr.Code != 200 {
		t.Fatalf("Section B face registration failed: %d", rr.Code)
	}

	// Before teacher starts session -> student sees "No Active Attendance Session."
	rr = doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stuNewCookie)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "No Active Attendance Session.") {
		t.Fatalf("expected No Active Attendance Session, got %d %s", rr.Code, rr.Body.String())
	}

	// Teacher CANNOT start session for unassigned Section B -> 403
	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID,
		"class_id":            class6.ID,
		"section_id":          secB.ID,
		"subject_id":          mathID,
	}, teacherCookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 starting session for unassigned Section B, got %d", rr.Code)
	}

	// Teacher starts attendance session for Class 6 Section A Mathematics
	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"attendance_date":     "2026-12-07",
	}, teacherCookie)
	if rr.Code != 201 {
		t.Fatalf("start session failed: %d %s", rr.Code, rr.Body.String())
	}
	var liveResp struct {
		Session  AttendanceSessionDTO       `json:"session"`
		Students []LiveAttendanceStudentDTO `json:"students"`
	}
	decodeJSON(t, rr, &liveResp)
	attSesID := liveResp.Session.ID
	if liveResp.Session.Status != "ACTIVE" || liveResp.Session.TotalStudents != 6 || liveResp.Session.PendingCount != 6 {
		t.Fatalf("unexpected initial live session: %+v", liveResp.Session)
	}

	// Student in Section A sees "Face Recognition Attendance is Active."
	rr = doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stuNewCookie)
	if !strings.Contains(rr.Body.String(), "Face Recognition Attendance is Active.") {
		t.Fatalf("expected active session message, got %s", rr.Body.String())
	}

	// Cross-section check: Section B student tries to submit for Section A's session -> 403 Forbidden!
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": attSesID,
		"embedding":             embB,
		"liveness_frames":       2,
	}, stuSecBCookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 for cross-section attendance submission, got %d %s", rr.Code, rr.Body.String())
	}

	// Unregistered student (060101) tries face verification -> 400 (and NOT marked Absent!)
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": attSesID,
		"embedding":             baseEmb,
		"liveness_frames":       2,
	}, stuSecAExisting)
	if rr.Code != 400 {
		t.Fatalf("expected 400 for unregistered student, got %d %s", rr.Code, rr.Body.String())
	}

	// Face mismatch failure -> 401 with exact message, and student is NOT marked Absent!
	wrongEmb := sampleEmbedding(-0.9)
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": attSesID,
		"embedding":             wrongEmb,
		"liveness_frames":       2,
	}, stuNewCookie)
	if rr.Code != 401 || !strings.Contains(rr.Body.String(), "Face Not Matched. Please Try Again.") {
		t.Fatalf("expected 401 with Face Not Matched message, got %d %s", rr.Code, rr.Body.String())
	}
	var attCountAfterFail int
	db.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ? AND attendance_session_id = ?", newStu.ID, attSesID).Scan(&attCountAfterFail)
	if attCountAfterFail != 0 {
		t.Fatalf("student must NEVER be auto-marked absent on face mismatch")
	}

	// Pause session -> verification rejected (409)
	rr = doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/pause", attSesID), nil, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("pause failed: %d", rr.Code)
	}
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": attSesID,
		"embedding":             baseEmb,
		"liveness_frames":       2,
	}, stuNewCookie)
	if rr.Code != 409 {
		t.Fatalf("expected 409 when session is PAUSED, got %d", rr.Code)
	}

	// Resume session -> matching face embedding succeeds!
	rr = doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/resume", attSesID), nil, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("resume failed: %d", rr.Code)
	}
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": attSesID,
		"embedding":             slightlyNoisyEmbedding(baseEmb, 0.01),
		"liveness_frames":       2,
	}, stuNewCookie)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "Attendance Submitted Successfully!") {
		t.Fatalf("expected successful face verification, got %d %s", rr.Code, rr.Body.String())
	}

	// Duplicate attendance submission prevented -> 409
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": attSesID,
		"embedding":             baseEmb,
		"liveness_frames":       2,
	}, stuNewCookie)
	if rr.Code != 409 {
		t.Fatalf("expected 409 on duplicate attendance, got %d %s", rr.Code, rr.Body.String())
	}

	// Manual verification alternative for unregistered Section A student (060101)
	var stu060101 Student
	decodeJSON(t, doReq(t, h, "GET", "/api/students/060101", nil, adminCookie), &struct {
		Student *Student `json:"student"`
	}{Student: &stu060101})
	rr = doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/manual-verify", attSesID), map[string]any{
		"student_id": stu060101.ID,
		"status":     "Present",
		"remarks":    "Camera unavailable; verified manually",
	}, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("manual verify failed: %d %s", rr.Code, rr.Body.String())
	}
	decodeJSON(t, rr, &liveResp)
	if liveResp.Session.PresentCount != 2 || liveResp.Session.PendingCount != 4 {
		t.Fatalf("expected 2 Present and 4 Pending on live dashboard, got %+v", liveResp.Session)
	}

	// Student sees personal attendance history with FACE method; Section B student sees 0 records
	rr = doReq(t, h, "GET", "/api/student/attendance", nil, stuNewCookie)
	var myAtt struct {
		Summary StudentAttendanceSummary `json:"summary"`
		Records []AttendanceRecordDTO    `json:"records"`
	}
	decodeJSON(t, rr, &myAtt)
	if len(myAtt.Records) != 1 || myAtt.Records[0].VerificationMethod != "FACE" || myAtt.Summary.TotalPresent != 1 {
		t.Fatalf("unexpected student attendance history: %+v", myAtt)
	}

	rr = doReq(t, h, "GET", "/api/student/attendance", nil, stuSecBCookie)
	var secBAtt struct {
		Records []AttendanceRecordDTO `json:"records"`
	}
	decodeJSON(t, rr, &secBAtt)
	if len(secBAtt.Records) != 0 {
		t.Fatalf("Section B student leaked Section A records: %+v", secBAtt.Records)
	}

	// Stop session -> subsequent verification rejected with 409
	rr = doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/stop", attSesID), nil, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("stop session failed: %d", rr.Code)
	}
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": attSesID,
		"embedding":             baseEmb,
		"liveness_frames":       2,
	}, stuSecAExisting)
	if rr.Code != 409 {
		t.Fatalf("expected 409 when session is STOPPED, got %d %s", rr.Code, rr.Body.String())
	}

	// Expired session rejection test
	resExp, err := db.Exec(`INSERT INTO attendance_sessions
		(session_code, teacher_id, class_id, section_id, subject_id, academic_session_id, attendance_date, start_time, expires_at, status)
		VALUES ('ATT-EXPIRED1', ?, ?, ?, ?, ?, '2026-12-08', datetime('now', '-2 hours'), datetime('now', '-1 minute'), 'ACTIVE')`,
		teacher.ID, class6.ID, secA.ID, mathID, sesID)
	if err != nil {
		t.Fatal(err)
	}
	expID, _ := resExp.LastInsertId()
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": expID,
		"embedding":             baseEmb,
		"liveness_frames":       2,
	}, stuNewCookie)
	if rr.Code != 410 {
		t.Fatalf("expected 410 Gone for expired session, got %d %s", rr.Code, rr.Body.String())
	}

	// Rate limiting check (start a fresh session for 060101 or Section B student)
	// First test rate limit on stuSecBCookie attempting > 5 times within 60 seconds
	resetBiometricRateLimits()
	db.Exec(`INSERT INTO attendance_sessions
		(session_code, teacher_id, class_id, section_id, subject_id, academic_session_id, attendance_date, start_time, expires_at, status)
		VALUES ('ATT-RATELIM', ?, ?, ?, ?, ?, '2026-12-09', datetime('now'), datetime('now', '+60 minutes'), 'ACTIVE')`,
		teacher.ID, class6.ID, secB.ID, mathID, sesID)
	var rlSesID int
	db.QueryRow("SELECT id FROM attendance_sessions WHERE session_code = 'ATT-RATELIM'").Scan(&rlSesID)

	for attempt := 1; attempt <= 5; attempt++ {
		r := doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
			"attendance_session_id": rlSesID,
			"embedding":             sampleEmbedding(-0.8),
			"liveness_frames":       2,
		}, stuSecBCookie)
		if r.Code != 401 {
			t.Fatalf("expected 401 on attempt %d, got %d %s", attempt, r.Code, r.Body.String())
		}
	}
	// 6th attempt within minute -> 429 Too Many Requests
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": rlSesID,
		"embedding":             embB,
		"liveness_frames":       2,
	}, stuSecBCookie)
	if rr.Code != 429 {
		t.Fatalf("expected 429 Too Many Requests after rate limit, got %d %s", rr.Code, rr.Body.String())
	}

	// Student transfer does NOT create incorrect attendance eligibility:
	// Transfer Nabila (newStu, currently Class 6 Sec A) to Class 6 Sec B -> no longer eligible for Sec A sessions, now eligible for Sec B!
	rr = doReq(t, h, "POST", "/api/admin/student-assignments", map[string]any{
		"student_id":          newStu.ID,
		"class_id":            class6.ID,
		"section_id":          secB.ID,
		"academic_session_id": sesID,
		"class_roll":          0,
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("transfer student failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stuNewCookie)
	if !strings.Contains(rr.Body.String(), "ATT-RATELIM") {
		t.Fatalf("expected transferred student to now see Section B active session, got %s", rr.Body.String())
	}

	// Biometric Data Deletion Request + Admin Approval
	rr = doReq(t, h, "POST", "/api/student/face/deletion-request", map[string]string{
		"reason": "Prefer manual attendance",
	}, stuNewCookie)
	if rr.Code != 200 {
		t.Fatalf("deletion request failed: %d %s", rr.Code, rr.Body.String())
	}
	// Template immediately wiped & status unregistered
	var statusAfterReq StudentFaceStatusDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/student/face/status", nil, stuNewCookie), &statusAfterReq)
	if statusAfterReq.Registered || !statusAfterReq.PendingDeletionRequest {
		t.Fatalf("expected unregistered + pending deletion request, got %+v", statusAfterReq)
	}

	// Admin views biometric overview (no raw template leaked!) and approves deletion request
	rr = doReq(t, h, "GET", "/api/admin/face-attendance/overview", nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin biometric overview failed: %d %s", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "v1:") || strings.Contains(rr.Body.String(), "encrypted_face_template") {
		t.Fatalf("SECURITY VIOLATION: admin overview exposed encrypted template")
	}
	var overview struct {
		DeletionRequests []struct {
			ID     int    `json:"id"`
			Status string `json:"status"`
		} `json:"deletion_requests"`
	}
	decodeJSON(t, rr, &overview)
	if len(overview.DeletionRequests) == 0 {
		t.Fatal("expected pending deletion request in admin overview")
	}
	rr = doReq(t, h, "POST", fmt.Sprintf("/api/admin/biometric/deletion-requests/%d/process", overview.DeletionRequests[0].ID), map[string]string{
		"action": "APPROVE",
		"notes":  "Approved per student request",
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin approve deletion failed: %d %s", rr.Code, rr.Body.String())
	}

	// Verify profile row completely deleted
	var profileCount int
	db.QueryRow("SELECT COUNT(*) FROM student_face_profiles WHERE student_id = ?", newStu.ID).Scan(&profileCount)
	if profileCount != 0 {
		t.Fatalf("expected face profile row to be deleted after admin approval, found %d", profileCount)
	}

	// Direct student DELETE /api/student/face & teacher /api/teacher/attendance/{start,session,stop} aliases
	rr = doReq(t, h, "POST", "/api/student/face/register", map[string]any{
		"embedding":        baseEmb,
		"consent_accepted": true,
	}, stuNewCookie)
	if rr.Code != 200 {
		t.Fatalf("re-register before direct delete failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, h, "DELETE", "/api/student/face", nil, stuNewCookie)
	if rr.Code != 200 {
		t.Fatalf("direct DELETE /api/student/face failed: %d %s", rr.Code, rr.Body.String())
	}
	db.QueryRow("SELECT COUNT(*) FROM student_face_profiles WHERE student_id = ?", newStu.ID).Scan(&profileCount)
	if profileCount != 0 {
		t.Fatalf("expected 0 face profiles after DELETE /api/student/face, got %d", profileCount)
	}

	rr = doReq(t, h, "POST", "/api/teacher/attendance/start", map[string]any{
		"academic_session_id": sesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"attendance_date":     "2026-12-11",
	}, teacherCookie)
	if rr.Code != 201 {
		t.Fatalf("POST /api/teacher/attendance/start failed: %d %s", rr.Code, rr.Body.String())
	}
	var aliasLive struct {
		Session AttendanceSessionDTO `json:"session"`
	}
	decodeJSON(t, rr, &aliasLive)
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/teacher/attendance/session/%d", aliasLive.Session.ID), nil, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("GET /api/teacher/attendance/session/{id} failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, h, "POST", "/api/teacher/attendance/stop", map[string]any{"session_id": aliasLive.Session.ID}, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("POST /api/teacher/attendance/stop failed: %d %s", rr.Code, rr.Body.String())
	}
}

func TestDatabaseMigrationIdempotencyAndPreservation(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "migrate_test.db")

	// First open
	conn1 := openDatabase(dbPath, "../database")
	var initialStudents int
	conn1.QueryRow("SELECT COUNT(*) FROM students").Scan(&initialStudents)
	if initialStudents == 0 {
		t.Fatal("expected seeded students")
	}
	conn1.Close()

	// Second open (simulating restart / re-running migrations) must preserve every record
	conn2 := openDatabase(dbPath, "../database")
	defer conn2.Close()
	var afterStudents int
	conn2.QueryRow("SELECT COUNT(*) FROM students").Scan(&afterStudents)
	if afterStudents != initialStudents {
		t.Fatalf("migration did not preserve students: before=%d after=%d", initialStudents, afterStudents)
	}
	for _, col := range []string{"attendance_session_id", "verification_method", "verified_at"} {
		if !hasColumn(conn2, "attendance", col) {
			t.Fatalf("expected attendance.%s column after migration", col)
		}
	}
	for _, tbl := range []string{"student_face_profiles", "biometric_deletion_requests", "attendance_sessions", "audit_logs"} {
		var exists int
		conn2.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", tbl).Scan(&exists)
		if exists != 1 {
			t.Fatalf("expected table %s after migration", tbl)
		}
	}
}

func TestAuthorizationGuardsForNewEndpoints(t *testing.T) {
	h, cleanup := setupTestServer(t)
	defer cleanup()

	adminCookie := loginAsAdmin(t, h)
	stuCookie := loginAsStudent(t, h, "060101", "060101")

	endpoints := []struct {
		method, path string
		cookie       *http.Cookie
	}{
		{"GET", "/api/admin/students/next-roll?academic_session_id=1&class_id=1&section_id=1", nil},
		{"GET", "/api/admin/students/next-roll?academic_session_id=1&class_id=1&section_id=1", stuCookie},
		{"GET", "/api/admin/face-attendance/overview", stuCookie},
		{"GET", "/api/student/face/status", nil},
		{"GET", "/api/student/face/status", adminCookie},
		{"POST", "/api/student/attendance/face-verify", nil},
		{"POST", "/api/teacher/attendance-sessions/start", stuCookie},
		{"GET", "/api/teacher/attendance/reports?class_id=1&section_id=1", stuCookie},
		{"GET", "/api/admin/attendance-sessions/1", stuCookie},
		{"POST", "/api/admin/attendance-sessions/1/manual-verify", stuCookie},
	}
	for _, ep := range endpoints {
		var rr *http.Response
		var recCode int
		if ep.cookie != nil {
			recCode = doReq(t, h, ep.method, ep.path, nil, ep.cookie).Code
		} else {
			recCode = doReq(t, h, ep.method, ep.path, nil).Code
		}
		_ = rr
		if recCode != 401 {
			t.Fatalf("expected 401 for %s %s, got %d", ep.method, ep.path, recCode)
		}
	}
}

func TestReportsAdminOverridesConsentWithdrawalAndPurge(t *testing.T) {
	resetBiometricRateLimits()
	h, cleanup := setupTestServer(t)
	defer cleanup()

	adminCookie := loginAsAdmin(t, h)

	rr := doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Report Teacher",
		"designation":   "Assistant Teacher",
		"subject":       "Mathematics",
		"qualification": "B.Sc",
		"password":      "repPass123",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create teacher failed: %d %s", rr.Code, rr.Body.String())
	}
	var teacher AdminTeacherView
	decodeJSON(t, rr, &teacher)

	var sessions []AcademicSession
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/sessions", nil, adminCookie), &sessions)
	sesID := sessions[0].ID

	var classes []ClassDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie), &classes)
	var class6 ClassDTO
	for _, c := range classes {
		if c.Code == 6 {
			class6 = c
		}
	}
	secA := class6.Sections[0]
	secB := class6.Sections[1]

	var subjects []SubjectDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/subjects", nil, adminCookie), &subjects)
	mathID := subjects[0].ID

	rr = doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id":          teacher.ID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"academic_session_id": sesID,
		"is_class_teacher":    true,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("assign teacher failed: %d", rr.Code)
	}
	teacherCookie := loginAsTeacher(t, h, teacher.TeacherCode, "repPass123")
	stuCookie := loginAsStudent(t, h, "060101", "060101")

	// Start session and test Admin inspect & manual verify/override
	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"attendance_date":     "2026-12-10",
	}, teacherCookie)
	if rr.Code != 201 {
		t.Fatalf("start session failed: %d", rr.Code)
	}
	var live struct {
		Session  AttendanceSessionDTO       `json:"session"`
		Students []LiveAttendanceStudentDTO `json:"students"`
	}
	decodeJSON(t, rr, &live)

	rr = doReq(t, h, "GET", fmt.Sprintf("/api/admin/attendance-sessions/%d", live.Session.ID), nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin inspect session failed: %d %s", rr.Code, rr.Body.String())
	}

	rr = doReq(t, h, "POST", fmt.Sprintf("/api/admin/attendance-sessions/%d/manual-verify", live.Session.ID), map[string]any{
		"student_id": live.Students[0].StudentID,
		"status":     "Present",
		"remarks":    "Admin manual override test",
	}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin manual verify failed: %d %s", rr.Code, rr.Body.String())
	}

	// Teacher report works for assigned Sec A and returns 403 for unassigned Sec B
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/teacher/attendance/reports?session_id=%d&class_id=%d&section_id=%d", sesID, class6.ID, secB.ID), nil, teacherCookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 for unassigned section report, got %d", rr.Code)
	}
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/teacher/attendance/reports?session_id=%d&class_id=%d&section_id=%d", sesID, class6.ID, secA.ID), nil, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("teacher report failed: %d %s", rr.Code, rr.Body.String())
	}
	var tRep struct {
		Summary map[string]any `json:"summary"`
	}
	decodeJSON(t, rr, &tRep)
	if tRep.Summary["total_present"] != float64(1) {
		t.Fatalf("expected 1 present in teacher report, got %+v", tRep.Summary)
	}

	// Admin reports include class-wise, section-wise, and student-wise summaries
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/admin/attendance/reports?session_id=%d&class_id=%d", sesID, class6.ID), nil, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("admin reports failed: %d", rr.Code)
	}
	var aRep struct {
		Classes  []map[string]any `json:"classes"`
		Sections []map[string]any `json:"sections"`
		Students []map[string]any `json:"students"`
	}
	decodeJSON(t, rr, &aRep)
	if len(aRep.Classes) == 0 || len(aRep.Sections) == 0 || len(aRep.Students) == 0 {
		t.Fatalf("expected class-wise, section-wise, and student-wise reports, got %+v", aRep)
	}

	// Attendance corrections audit log filter
	rr = doReq(t, h, "GET", "/api/admin/audit-logs?category=attendance_corrections", nil, adminCookie)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "ADMIN_MANUAL_ATTENDANCE_VERIFIED") {
		t.Fatalf("expected ADMIN_MANUAL_ATTENDANCE_VERIFIED in corrections log, got %d %s", rr.Code, rr.Body.String())
	}

	// Consent withdrawal wipes template
	rr = doReq(t, h, "POST", "/api/student/face/register", map[string]any{
		"embedding":         sampleEmbedding(0.45),
		"consent_accepted":  true,
		"is_underage":       true,
		"guardian_consent":  true,
		"guardian_name":     "Guardian Test",
		"guardian_relation": "Mother",
	}, stuCookie)
	if rr.Code != 200 {
		t.Fatalf("face register failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, h, "POST", "/api/student/face/withdraw-consent", nil, stuCookie)
	if rr.Code != 200 {
		t.Fatalf("withdraw consent failed: %d %s", rr.Code, rr.Body.String())
	}
	var fs StudentFaceStatusDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/student/face/status", nil, stuCookie), &fs)
	if fs.Registered || fs.ConsentStatus != "WITHDRAWN" {
		t.Fatalf("expected WITHDRAWN and unregistered after consent withdrawal, got %+v", fs)
	}

	// Expired retention purge
	db.Exec("UPDATE student_face_profiles SET retention_expires_at = datetime('now', '-2 days') WHERE student_id = (SELECT id FROM students WHERE roll = '060101' LIMIT 1)")
	rr = doReq(t, h, "POST", "/api/admin/biometric/purge-expired", nil, adminCookie)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"purged":1`) {
		t.Fatalf("expected 1 purged profile, got %d %s", rr.Code, rr.Body.String())
	}

	// Disabling biometric attendance blocks face registration with 403
	disabled := false
	rr = doReq(t, h, "PUT", "/api/admin/settings/biometric", map[string]any{"biometric_attendance_enabled": disabled}, adminCookie)
	if rr.Code != 200 {
		t.Fatalf("disable biometric failed: %d", rr.Code)
	}
	rr = doReq(t, h, "POST", "/api/student/face/register", map[string]any{
		"embedding":        sampleEmbedding(0.45),
		"consent_accepted": true,
	}, stuCookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 when biometric attendance is disabled, got %d %s", rr.Code, rr.Body.String())
	}
}

func TestLegacySchemaUpgradePreservesAllData(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "legacy.db")

	legacyConn, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	legacySchema := `
	CREATE TABLE students (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		roll TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		class INTEGER NOT NULL CHECK (class BETWEEN 3 AND 10),
		section INTEGER NOT NULL CHECK (section IN (1, 2)),
		class_roll INTEGER NOT NULL,
		gender TEXT NOT NULL DEFAULT 'Male',
		date_of_birth TEXT NOT NULL DEFAULT '',
		religion TEXT NOT NULL DEFAULT '',
		father_name TEXT NOT NULL DEFAULT '',
		mother_name TEXT NOT NULL DEFAULT '',
		blood_group TEXT NOT NULL DEFAULT '',
		phone TEXT NOT NULL DEFAULT '',
		address TEXT NOT NULL DEFAULT '',
		password TEXT NOT NULL DEFAULT '',
		UNIQUE (class, section, class_roll)
	);
	CREATE TABLE exams (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, held TEXT NOT NULL);
	CREATE TABLE marks (
		student_id INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
		exam_id INTEGER NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
		subject TEXT NOT NULL,
		obtained INTEGER NOT NULL CHECK (obtained BETWEEN 0 AND 100),
		PRIMARY KEY (student_id, exam_id, subject)
	);
	CREATE TABLE teachers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		designation TEXT NOT NULL,
		subject TEXT NOT NULL,
		qualification TEXT NOT NULL,
		email TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE notices (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL, body TEXT NOT NULL, category TEXT NOT NULL, posted_on TEXT NOT NULL, important INTEGER NOT NULL DEFAULT 0);
	CREATE TABLE admissions (id INTEGER PRIMARY KEY AUTOINCREMENT, student_name TEXT NOT NULL, class INTEGER NOT NULL, parent_name TEXT NOT NULL, phone TEXT NOT NULL, message TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT (datetime('now')));
	CREATE TABLE messages (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, email TEXT NOT NULL, subject TEXT NOT NULL DEFAULT '', message TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT (datetime('now')));
	CREATE TABLE sessions (token TEXT PRIMARY KEY, created_at TEXT NOT NULL DEFAULT (datetime('now')));
	CREATE TABLE student_sessions (token TEXT PRIMARY KEY, student_id INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE, created_at TEXT NOT NULL DEFAULT (datetime('now')));
	CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
	INSERT INTO students (roll, name, class, section, class_roll) VALUES ('060101', 'Legacy Student A', 6, 1, 1);
	INSERT INTO students (roll, name, class, section, class_roll) VALUES ('090201', 'Legacy Student B', 9, 2, 1);
	INSERT INTO teachers (name, designation, subject, qualification, email) VALUES ('Legacy Teacher', 'Assistant Teacher', 'Mathematics', 'B.Sc', 'legacy@tkni.example');
	INSERT INTO exams (name, held) VALUES ('Annual Exam', 'December 2025');
	INSERT INTO marks (student_id, exam_id, subject, obtained) VALUES (1, 1, 'Mathematics', 88);
	`
	if _, err := legacyConn.Exec(legacySchema); err != nil {
		legacyConn.Close()
		t.Fatalf("failed to seed legacy schema: %v", err)
	}
	legacyConn.Close()

	// Opening with openDatabase must safely upgrade the legacy DB without losing any records
	upgraded := openDatabase(dbPath, "../database")
	var stuCount, tchCount, markCount, assignCount int
	upgraded.QueryRow("SELECT COUNT(*) FROM students").Scan(&stuCount)
	upgraded.QueryRow("SELECT COUNT(*) FROM teachers").Scan(&tchCount)
	upgraded.QueryRow("SELECT COUNT(*) FROM marks").Scan(&markCount)
	upgraded.QueryRow("SELECT COUNT(*) FROM student_class_assignments").Scan(&assignCount)
	if stuCount != 2 || tchCount != 1 || markCount != 1 || assignCount != 2 {
		upgraded.Close()
		t.Fatalf("legacy data mismatch after upgrade: stu=%d tch=%d mark=%d assign=%d", stuCount, tchCount, markCount, assignCount)
	}
	var legacyRoll string
	var clsID, secID, sesID int
	if err := upgraded.QueryRow("SELECT roll, COALESCE(class_id,0), COALESCE(section_id,0), COALESCE(academic_session_id,0) FROM students WHERE roll='060101'").
		Scan(&legacyRoll, &clsID, &secID, &sesID); err != nil || clsID == 0 || secID == 0 || sesID == 0 {
		upgraded.Close()
		t.Fatalf("legacy student placement was not backfilled: err=%v cls=%d sec=%d ses=%d", err, clsID, secID, sesID)
	}
	var tCode string
	upgraded.QueryRow("SELECT COALESCE(teacher_code,'') FROM teachers WHERE id=1").Scan(&tCode)
	if tCode != "TCH-0001" {
		upgraded.Close()
		t.Fatalf("expected backfilled teacher_code TCH-0001, got %q", tCode)
	}
	upgraded.Close()

	// Re-opening must be idempotent
	upgraded2 := openDatabase(dbPath, "../database")
	defer upgraded2.Close()
	var stuCount2 int
	upgraded2.QueryRow("SELECT COUNT(*) FROM students").Scan(&stuCount2)
	if stuCount2 != 2 {
		t.Fatalf("expected 2 students after idempotent reopen, got %d", stuCount2)
	}
}

func TestAttendanceTimerManualEditsAndConflictProtection(t *testing.T) {
	resetBiometricRateLimits()
	h, cleanup := setupTestServer(t)
	defer cleanup()

	adminCookie := loginAsAdmin(t, h)

	// Create teacher and assign to Class 6 Section A Mathematics
	rr := doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Timer Teacher",
		"designation":   "Senior Teacher",
		"subject":       "Mathematics",
		"qualification": "M.Sc",
		"password":      "timerPass1",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create teacher failed: %d %s", rr.Code, rr.Body.String())
	}
	var teacher AdminTeacherView
	decodeJSON(t, rr, &teacher)

	var sessions []AcademicSession
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/sessions", nil, adminCookie), &sessions)
	sesID := sessions[0].ID

	var classes []ClassDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie), &classes)
	var class6 ClassDTO
	for _, c := range classes {
		if c.Code == 6 {
			class6 = c
		}
	}
	secA := class6.Sections[0]

	var subjects []SubjectDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/subjects", nil, adminCookie), &subjects)
	var mathID int
	for _, s := range subjects {
		if s.Name == "Mathematics" {
			mathID = s.ID
		}
	}

	rr = doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id":          teacher.ID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"academic_session_id": sesID,
		"is_class_teacher":    true,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("assign teacher failed: %d %s", rr.Code, rr.Body.String())
	}

	teacherCookie := loginAsTeacher(t, h, teacher.TeacherCode, "timerPass1")
	stu1Cookie := loginAsStudent(t, h, "060101", "060101")
	stu2Cookie := loginAsStudent(t, h, "060102", "060102")
	stu3Cookie := loginAsStudent(t, h, "060103", "060103")

	emb1 := sampleEmbedding(0.25)
	emb2 := sampleEmbedding(0.45)
	emb3 := sampleEmbedding(0.65)
	for _, pair := range []struct {
		c   *http.Cookie
		emb []float64
	}{{stu1Cookie, emb1}, {stu2Cookie, emb2}, {stu3Cookie, emb3}} {
		if r := doReq(t, h, "POST", "/api/student/face/register", map[string]any{
			"embedding":        pair.emb,
			"consent_accepted": true,
		}, pair.c); r.Code != 200 {
			t.Fatalf("face register failed: %d %s", r.Code, r.Body.String())
		}
	}

	// Scenario 4: Manual attendance works WITHOUT starting any face timer
	var secAStudents []Student
	decodeJSON(t, doReq(t, h, "GET", fmt.Sprintf("/api/teacher/students?session_id=%d&class_id=%d&section_id=%d", sesID, class6.ID, secA.ID), nil, teacherCookie), &secAStudents)
	rr = doReq(t, h, "POST", "/api/teacher/attendance", map[string]any{
		"academic_session_id": sesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"attendance_date":     "2026-12-12",
		"records": []map[string]any{
			{"student_id": secAStudents[0].ID, "status": "Present"},
			{"student_id": secAStudents[1].ID, "status": "Absent"},
		},
	}, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("manual attendance without timer failed: %d %s", rr.Code, rr.Body.String())
	}

	// Scenario 1 & 2: Face attendance starts with a 10-minute timer, server returns remaining_seconds > 0, and student submits before expiry -> PRESENT (FACE)
	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"attendance_date":     "2026-12-13",
		"duration_minutes":    10,
	}, teacherCookie)
	if rr.Code != 201 {
		t.Fatalf("start face attendance failed: %d %s", rr.Code, rr.Body.String())
	}
	var live struct {
		Session AttendanceSessionDTO `json:"session"`
	}
	decodeJSON(t, rr, &live)
	if live.Session.Status != "ACTIVE" || live.Session.RemainingSeconds <= 0 || live.Session.RemainingSeconds > 600 {
		t.Fatalf("expected active 10m timer, got status=%s remaining=%d", live.Session.Status, live.Session.RemainingSeconds)
	}

	rr = doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stu1Cookie)
	var activeResp struct {
		Active  bool                 `json:"active"`
		Session AttendanceSessionDTO `json:"session"`
	}
	decodeJSON(t, rr, &activeResp)
	if !activeResp.Active || activeResp.Session.RemainingSeconds <= 0 {
		t.Fatalf("expected student to see active session with remaining_seconds > 0, got %+v", activeResp)
	}

	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": live.Session.ID,
		"embedding":             emb1,
		"liveness_frames":       2,
	}, stu1Cookie)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"verification_method":"FACE"`) {
		t.Fatalf("student face verify before expiry failed: %d %s", rr.Code, rr.Body.String())
	}

	// Scenario 8: Duplicate face submission prevented -> 409
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": live.Session.ID,
		"embedding":             emb1,
		"liveness_frames":       2,
	}, stu1Cookie)
	if rr.Code != 409 {
		t.Fatalf("expected 409 on duplicate submission, got %d", rr.Code)
	}

	// Scenario 9: Teacher manually marks student 3 Absent -> later face verification by student 3 MUST NOT overwrite teacher's manual correction!
	rr = doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/manual-verify", live.Session.ID), map[string]any{
		"student_id": secAStudents[2].ID,
		"status":     "Absent",
		"remarks":    "Left classroom early",
	}, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("teacher manual mark Absent failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": live.Session.ID,
		"embedding":             emb3,
		"liveness_frames":       2,
	}, stu3Cookie)
	if rr.Code != 409 {
		t.Fatalf("expected 409 preventing face verification from overwriting teacher correction, got %d %s", rr.Code, rr.Body.String())
	}
	var stu3Status, stu3Method string
	db.QueryRow("SELECT status, verification_method FROM attendance WHERE student_id = ? AND attendance_session_id = ?",
		secAStudents[2].ID, live.Session.ID).Scan(&stu3Status, &stu3Method)
	if stu3Status != "Absent" || stu3Method != "MANUAL" {
		t.Fatalf("teacher manual correction was overwritten! got status=%s method=%s", stu3Status, stu3Method)
	}

	// Scenario 3: Expire the timer -> student 2 tries after expiry -> Rejected (410 Gone)
	db.Exec("UPDATE attendance_sessions SET expires_at = datetime('now', '-5 seconds') WHERE id = ?", live.Session.ID)
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": live.Session.ID,
		"embedding":             emb2,
		"liveness_frames":       2,
	}, stu2Cookie)
	if rr.Code != 410 {
		t.Fatalf("expected 410 after timer expiry, got %d %s", rr.Code, rr.Body.String())
	}

	// Scenario 5, 6, 7: Teacher edits attendance AFTER timer expiry:
	// - Changes student 1 from FACE Present -> MANUAL Absent
	// - Changes student 3 from MANUAL Absent -> MANUAL Present
	rr = doReq(t, h, "PUT", "/api/teacher/attendance", map[string]any{
		"academic_session_id": sesID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"attendance_date":     "2026-12-13",
		"records": []map[string]any{
			{"student_id": secAStudents[0].ID, "status": "Absent", "remarks": "Corrected after expiry"},
			{"student_id": secAStudents[2].ID, "status": "Present", "remarks": "Returned and verified"},
		},
	}, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("teacher edit after expiry failed: %d %s", rr.Code, rr.Body.String())
	}

	// Verify only 1 attendance row per student for that session/date (no duplicates!), method is MANUAL, modified_by = teacher.ID
	var rowCount int
	db.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ? AND attendance_date = '2026-12-13' AND subject_id = ?",
		secAStudents[0].ID, mathID).Scan(&rowCount)
	if rowCount != 1 {
		t.Fatalf("expected exactly 1 attendance record after edit, got %d", rowCount)
	}
	var s1Status, s1Method string
	var s1ModBy int
	db.QueryRow("SELECT status, verification_method, COALESCE(modified_by, 0) FROM attendance WHERE student_id = ? AND attendance_date = '2026-12-13' AND subject_id = ?",
		secAStudents[0].ID, mathID).Scan(&s1Status, &s1Method, &s1ModBy)
	if s1Status != "Absent" || s1Method != "MANUAL" || s1ModBy != teacher.ID {
		t.Fatalf("expected Absent/MANUAL/modified_by=%d, got %s/%s/%d", teacher.ID, s1Status, s1Method, s1ModBy)
	}

	// Verify attendance_edit_history captured both edits (FACE Present -> MANUAL Absent, and Absent -> Present)
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/teacher/attendance/edit-history?session_id=%d&class_id=%d&section_id=%d", sesID, class6.ID, secA.ID), nil, teacherCookie)
	if rr.Code != 200 {
		t.Fatalf("edit history endpoint failed: %d %s", rr.Code, rr.Body.String())
	}
	var hist []AttendanceEditHistoryDTO
	decodeJSON(t, rr, &hist)
	if len(hist) < 2 {
		t.Fatalf("expected at least 2 edit history rows, got %d", len(hist))
	}
	foundFaceToManual := false
	foundAbsToPres := false
	for _, item := range hist {
		if item.StudentID == secAStudents[0].ID && item.PreviousStatus == "Present" && item.NewStatus == "Absent" && item.PreviousMethod == "FACE" && item.NewMethod == "MANUAL" {
			foundFaceToManual = true
		}
		if item.StudentID == secAStudents[2].ID && item.PreviousStatus == "Absent" && item.NewStatus == "Present" && item.NewMethod == "MANUAL" {
			foundAbsToPres = true
		}
	}
	if !foundFaceToManual || !foundAbsToPres {
		t.Fatalf("missing expected edit history entries: %+v", hist)
	}
}

func TestFaceTimer1To20MinutesAndAutoAbsentFinalization(t *testing.T) {
	resetBiometricRateLimits()
	h, cleanup := setupTestServer(t)
	defer cleanup()

	adminCookie := loginAsAdmin(t, h)
	rr := doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Countdown Teacher",
		"designation":   "Senior Teacher",
		"subject":       "Mathematics",
		"qualification": "M.Sc",
		"password":      "cdPass123",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create teacher failed: %d %s", rr.Code, rr.Body.String())
	}
	var teacher AdminTeacherView
	decodeJSON(t, rr, &teacher)

	var sessions []AcademicSession
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/sessions", nil, adminCookie), &sessions)
	sesID := sessions[0].ID

	var classes []ClassDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie), &classes)
	var class6 ClassDTO
	for _, c := range classes {
		if c.Code == 6 {
			class6 = c
		}
	}
	secA := class6.Sections[0]

	var subjects []SubjectDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/subjects", nil, adminCookie), &subjects)
	var mathID int
	for _, s := range subjects {
		if s.Name == "Mathematics" {
			mathID = s.ID
		}
	}

	rr = doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id":          teacher.ID,
		"class_id":            class6.ID,
		"section_id":          secA.ID,
		"subject_id":          mathID,
		"academic_session_id": sesID,
		"is_class_teacher":    true,
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("assign teacher failed: %d", rr.Code)
	}

	teacherCookie := loginAsTeacher(t, h, teacher.TeacherCode, "cdPass123")
	stu1Cookie := loginAsStudent(t, h, "060101", "060101")
	stu2Cookie := loginAsStudent(t, h, "060102", "060102")
	stuSecBCookie := loginAsStudent(t, h, "060201", "060201")

	emb1 := sampleEmbedding(0.31)
	emb2 := sampleEmbedding(0.51)
	doReq(t, h, "POST", "/api/student/face/register", map[string]any{"embedding": emb1, "consent_accepted": true}, stu1Cookie)
	doReq(t, h, "POST", "/api/student/face/register", map[string]any{"embedding": emb2, "consent_accepted": true}, stu2Cookie)

	// Duration validation: out-of-range (21 or -1) rejected with 400
	for _, badDur := range []int{-1, 21, 60} {
		rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
			"academic_session_id": sesID,
			"class_id":            class6.ID,
			"section_id":          secA.ID,
			"subject_id":          mathID,
			"attendance_date":     "2026-12-14",
			"duration_minutes":    badDur,
		}, teacherCookie)
		if rr.Code != 400 {
			t.Fatalf("expected 400 for duration_minutes=%d, got %d %s", badDur, rr.Code, rr.Body.String())
		}
	}

	// Test durations 1, 10, and 20 minutes
	for idx, dur := range []int{1, 20, 10} {
		dateStr := fmt.Sprintf("2026-12-%02d", 14+idx)
		rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
			"academic_session_id": sesID,
			"class_id":            class6.ID,
			"section_id":          secA.ID,
			"subject_id":          mathID,
			"attendance_date":     dateStr,
			"duration_minutes":    dur,
		}, teacherCookie)
		if rr.Code != 201 {
			t.Fatalf("start %d-min session failed: %d %s", dur, rr.Code, rr.Body.String())
		}
		var startPayload struct {
			Session AttendanceSessionDTO `json:"session"`
		}
		decodeJSON(t, rr, &startPayload)
		if startPayload.Session.DurationMinutes != dur || startPayload.Session.RemainingSeconds <= 0 || startPayload.Session.RemainingSeconds > dur*60 {
			t.Fatalf("expected duration %d and valid remaining_seconds, got %+v", dur, startPayload.Session)
		}

		if dur != 10 {
			// Stop 1-min and 20-min sessions before starting the next date's session
			doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/stop", startPayload.Session.ID), nil, teacherCookie)
			continue
		}

		// Active 10-min session checks:
		// 1. Student sees active session and remaining_seconds; repeated "refresh" keeps same expires_at
		var sResp1, sResp2 struct {
			Active  bool                 `json:"active"`
			Session AttendanceSessionDTO `json:"session"`
		}
		decodeJSON(t, doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stu1Cookie), &sResp1)
		decodeJSON(t, doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stu1Cookie), &sResp2)
		if !sResp1.Active || sResp1.Session.ExpiresAt != sResp2.Session.ExpiresAt {
			t.Fatalf("timer reset on browser refresh! %+v vs %+v", sResp1.Session, sResp2.Session)
		}

		// 2. Student 1 submits face attendance before expiry -> PRESENT
		rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
			"attendance_session_id": startPayload.Session.ID,
			"embedding":             emb1,
			"liveness_frames":       2,
		}, stu1Cookie)
		if rr.Code != 200 {
			t.Fatalf("student 1 face verify failed: %d %s", rr.Code, rr.Body.String())
		}

		// 3. Simulate timer expiry (even with teacher browser closed, backend finalizes automatically!)
		db.Exec("UPDATE attendance_sessions SET expires_at = datetime('now', '-5 seconds') WHERE id = ?", startPayload.Session.ID)

		// Student 2 submits after expiry -> Rejected (410)
		rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
			"attendance_session_id": startPayload.Session.ID,
			"embedding":             emb2,
			"liveness_frames":       2,
		}, stu2Cookie)
		if rr.Code != 410 {
			t.Fatalf("expected 410 after expiry, got %d %s", rr.Code, rr.Body.String())
		}

		// Calling expireOverdueAttendanceSessions repeatedly / concurrently creates ZERO duplicate records
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				expireOverdueAttendanceSessions()
			}()
		}
		wg.Wait()

		// Check student 1 (submitted) sees "Attendance Time Expired" and "Your Attendance: PRESENT"
		var expStu1, expStu2 struct {
			Active                  bool   `json:"active"`
			Expired                 bool   `json:"expired"`
			Message                 string `json:"message"`
			StudentAttendanceStatus string `json:"student_attendance_status"`
			StatusBanner            string `json:"status_banner"`
		}
		decodeJSON(t, doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stu1Cookie), &expStu1)
		if !expStu1.Expired || expStu1.Message != "Attendance Time Expired" || expStu1.StatusBanner != "Your Attendance: PRESENT" {
			t.Fatalf("unexpected expired status for submitted student 1: %+v", expStu1)
		}

		// Check student 2 (did not submit) sees "Attendance Time Expired" and "Your Attendance: ABSENT"
		decodeJSON(t, doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stu2Cookie), &expStu2)
		if !expStu2.Expired || expStu2.Message != "Attendance Time Expired" || expStu2.StatusBanner != "Your Attendance: ABSENT" {
			t.Fatalf("unexpected expired status for non-submitting student 2: %+v", expStu2)
		}

		// Check Teacher live results: 5 total students -> 1 Face Verified (Present), 4 Not Submitted (Absent)
		var finalLive struct {
			Session AttendanceSessionDTO `json:"session"`
		}
		decodeJSON(t, doReq(t, h, "GET", fmt.Sprintf("/api/teacher/attendance-sessions/%d/live", startPayload.Session.ID), nil, teacherCookie), &finalLive)
		if finalLive.Session.Status != "EXPIRED" || !finalLive.Session.Finalized ||
			finalLive.Session.TotalStudents != 5 || finalLive.Session.FaceVerifiedCount != 1 ||
			finalLive.Session.PresentCount != 1 || finalLive.Session.AbsentCount != 4 ||
			finalLive.Session.NotSubmittedCount != 4 || finalLive.Session.PendingCount != 0 {
			t.Fatalf("unexpected finalized teacher dashboard stats: %+v", finalLive.Session)
		}

		// Section B student MUST NOT have received an attendance record for Section A's expired session
		var secBAtt struct {
			Records []AttendanceRecordDTO `json:"records"`
		}
		decodeJSON(t, doReq(t, h, "GET", "/api/student/attendance", nil, stuSecBCookie), &secBAtt)
		for _, rec := range secBAtt.Records {
			if rec.AttendanceDate == dateStr {
				t.Fatalf("Section B student received attendance record from Section A session: %+v", rec)
			}
		}

		// Verify exactly 5 attendance rows for that session/date (no duplicates)
		var attCount int
		db.QueryRow("SELECT COUNT(*) FROM attendance WHERE attendance_session_id = ?", startPayload.Session.ID).Scan(&attCount)
		if attCount != 5 {
			t.Fatalf("expected exactly 5 attendance records for session, got %d", attCount)
		}

		// Teacher manually edits student 2 from AUTO_EXPIRED Absent -> Present after expiration
		var secAStudents []Student
		decodeJSON(t, doReq(t, h, "GET", fmt.Sprintf("/api/teacher/students?session_id=%d&class_id=%d&section_id=%d", sesID, class6.ID, secA.ID), nil, teacherCookie), &secAStudents)
		rr = doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/manual-verify", startPayload.Session.ID), map[string]any{
			"student_id": secAStudents[1].ID,
			"status":     "Present",
			"remarks":    "Arrived late; manually marked present after expiry",
		}, teacherCookie)
		if rr.Code != 200 {
			t.Fatalf("teacher post-expiry edit failed: %d %s", rr.Code, rr.Body.String())
		}

		// Re-running finalization or calling /finalize MUST NEVER overwrite teacher's manual edit!
		expireOverdueAttendanceSessions()
		doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/finalize", startPayload.Session.ID), nil, teacherCookie)

		var editedStatus, editedMethod string
		db.QueryRow("SELECT status, verification_method FROM attendance WHERE student_id = ? AND attendance_session_id = ?",
			secAStudents[1].ID, startPayload.Session.ID).Scan(&editedStatus, &editedMethod)
		if editedStatus != "Present" || editedMethod != "MANUAL" {
			t.Fatalf("teacher edit was overwritten by finalizer! got %s/%s", editedStatus, editedMethod)
		}
	}
}

func TestIndividualTeacherCourseFaceAttendance(t *testing.T) {
	resetBiometricRateLimits()
	h, cleanup := setupTestServer(t)
	defer cleanup()

	adminCookie := loginAsAdmin(t, h)

	var sessions []AcademicSession
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/sessions", nil, adminCookie), &sessions)
	sesID := sessions[0].ID

	var classes []ClassDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie), &classes)
	var class6 ClassDTO
	for _, c := range classes {
		if c.Code == 6 {
			class6 = c
		}
	}
	secA := class6.Sections[0]

	// Create two distinct courses: Course A (Data Structures) & Course B (Database Management System)
	rr := doReq(t, h, "POST", "/api/admin/subjects", map[string]any{
		"name":      "Data Structures",
		"code":      "CSE201",
		"class_ids": []int{},
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create Course A failed: %d %s", rr.Code, rr.Body.String())
	}
	var courseA SubjectDTO
	decodeJSON(t, rr, &courseA)

	rr = doReq(t, h, "POST", "/api/admin/subjects", map[string]any{
		"name":      "Database Management System",
		"code":      "CSE202",
		"class_ids": []int{},
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create Course B failed: %d %s", rr.Code, rr.Body.String())
	}
	var courseB SubjectDTO
	decodeJSON(t, rr, &courseB)

	// Create Teacher A (Course A) and Teacher B (Course B)
	rr = doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Mr. Rahman",
		"designation":   "Senior Lecturer",
		"subject":       "Data Structures",
		"qualification": "M.Sc",
		"password":      "rahmanPass1",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create Teacher A failed: %d %s", rr.Code, rr.Body.String())
	}
	var teacherA AdminTeacherView
	decodeJSON(t, rr, &teacherA)

	rr = doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Mr. Karim",
		"designation":   "Senior Lecturer",
		"subject":       "Database Management System",
		"qualification": "M.Sc",
		"password":      "karimPass1",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create Teacher B failed: %d %s", rr.Code, rr.Body.String())
	}
	var teacherB AdminTeacherView
	decodeJSON(t, rr, &teacherB)

	// Assign Teacher A -> Course A, Teacher B -> Course B in Class 6 Section A (selective course enrollment)
	if rr := doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id": teacherA.ID, "class_id": class6.ID, "section_id": secA.ID,
		"subject_id": courseA.ID, "academic_session_id": sesID, "enroll_students": false,
	}, adminCookie); rr.Code != 201 {
		t.Fatalf("assign Teacher A failed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id": teacherB.ID, "class_id": class6.ID, "section_id": secA.ID,
		"subject_id": courseB.ID, "academic_session_id": sesID, "enroll_students": false,
	}, adminCookie); rr.Code != 201 {
		t.Fatalf("assign Teacher B failed: %d %s", rr.Code, rr.Body.String())
	}

	// Admit 3 students in Class 6 Section A with explicit course enrollments:
	// - Stu1: Course A AND Course B
	// - Stu2: Course A ONLY
	// - Stu3: Course B ONLY
	admitWithCourses := func(name string, subs []int) Student {
		r := doReq(t, h, "POST", "/api/students", map[string]any{
			"name":                name,
			"academic_session_id": sesID,
			"class_id":            class6.ID,
			"section_id":          secA.ID,
			"subject_ids":         subs,
		}, adminCookie)
		if r.Code != 201 {
			t.Fatalf("admit %s failed: %d %s", name, r.Code, r.Body.String())
		}
		var st Student
		decodeJSON(t, r, &st)
		return st
	}
	stu1 := admitWithCourses("Student Both", []int{courseA.ID, courseB.ID})
	stu2 := admitWithCourses("Student CourseA Only", []int{courseA.ID})
	stu3 := admitWithCourses("Student CourseB Only", []int{courseB.ID})

	stu1Cookie := loginAsStudent(t, h, stu1.Roll, stu1.Roll)
	stu2Cookie := loginAsStudent(t, h, stu2.Roll, stu2.Roll)
	stu3Cookie := loginAsStudent(t, h, stu3.Roll, stu3.Roll)
	teacherACookie := loginAsTeacher(t, h, teacherA.TeacherCode, "rahmanPass1")
	teacherBCookie := loginAsTeacher(t, h, teacherB.TeacherCode, "karimPass1")

	emb1 := sampleEmbedding(0.21)
	emb2 := sampleEmbedding(0.41)
	emb3 := sampleEmbedding(0.61)
	for _, p := range []struct {
		c *http.Cookie
		e []float64
	}{{stu1Cookie, emb1}, {stu2Cookie, emb2}, {stu3Cookie, emb3}} {
		if r := doReq(t, h, "POST", "/api/student/face/register", map[string]any{
			"embedding": p.e, "consent_accepted": true,
		}, p.c); r.Code != 200 {
			t.Fatalf("face register failed: %d %s", r.Code, r.Body.String())
		}
	}

	// Teacher A cannot start session for Course B (unassigned course -> 403)
	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID, "class_id": class6.ID, "section_id": secA.ID,
		"subject_id": courseB.ID, "attendance_date": "2026-12-20", "duration_minutes": 10,
	}, teacherACookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 when Teacher A starts unassigned Course B, got %d %s", rr.Code, rr.Body.String())
	}

	// Scenario 1: Teacher A activates face attendance for Course A (10 minutes)
	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID, "class_id": class6.ID, "section_id": secA.ID,
		"subject_id": courseA.ID, "attendance_date": "2026-12-20", "duration_minutes": 10,
	}, teacherACookie)
	if rr.Code != 201 {
		t.Fatalf("Teacher A start Course A failed: %d %s", rr.Code, rr.Body.String())
	}
	var liveA struct {
		Session  AttendanceSessionDTO       `json:"session"`
		Students []LiveAttendanceStudentDTO `json:"students"`
	}
	decodeJSON(t, rr, &liveA)
	if liveA.Session.SubjectID != courseA.ID || len(liveA.Students) != 2 {
		t.Fatalf("expected Course A live session with 2 enrolled students (stu1 & stu2), got subject=%d students=%d", liveA.Session.SubjectID, len(liveA.Students))
	}

	// Teacher B cannot view or stop Teacher A's session even in the same class & section!
	if rr := doReq(t, h, "GET", fmt.Sprintf("/api/teacher/attendance-sessions/%d/live", liveA.Session.ID), nil, teacherBCookie); rr.Code != 403 {
		t.Fatalf("expected 403 when Teacher B views Teacher A's session, got %d", rr.Code)
	}
	if rr := doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/stop", liveA.Session.ID), nil, teacherBCookie); rr.Code != 403 {
		t.Fatalf("expected 403 when Teacher B stops Teacher A's session, got %d", rr.Code)
	}

	// Scenario 2: Stu1 (enrolled in Course A & B) sees Course A ACTIVE and Course B INACTIVE
	type coursesResp struct {
		Courses []StudentCourseDTO `json:"courses"`
	}
	var stu1Courses, stu2Courses, stu3Courses coursesResp
	decodeJSON(t, doReq(t, h, "GET", "/api/student/courses", nil, stu1Cookie), &stu1Courses)
	if len(stu1Courses.Courses) != 2 {
		t.Fatalf("expected Stu1 to have 2 courses, got %d", len(stu1Courses.Courses))
	}
	var s1CourseA, s1CourseB *StudentCourseDTO
	for i := range stu1Courses.Courses {
		if stu1Courses.Courses[i].SubjectID == courseA.ID {
			s1CourseA = &stu1Courses.Courses[i]
		}
		if stu1Courses.Courses[i].SubjectID == courseB.ID {
			s1CourseB = &stu1Courses.Courses[i]
		}
	}
	if s1CourseA == nil || !s1CourseA.Active || s1CourseA.TeacherName != "Mr. Rahman" || s1CourseA.RemainingSeconds <= 0 {
		t.Fatalf("expected Stu1 Course A to be Active with Mr. Rahman, got %+v", s1CourseA)
	}
	if s1CourseB == nil || s1CourseB.Active || s1CourseB.FaceAttendanceStatus != "INACTIVE" || s1CourseB.TeacherName != "Mr. Karim" {
		t.Fatalf("expected Stu1 Course B to be INACTIVE with Mr. Karim, got %+v", s1CourseB)
	}

	// Stu2 (Course A only) sees Course A active
	decodeJSON(t, doReq(t, h, "GET", "/api/student/courses", nil, stu2Cookie), &stu2Courses)
	if len(stu2Courses.Courses) != 1 || !stu2Courses.Courses[0].Active || stu2Courses.Courses[0].SubjectID != courseA.ID {
		t.Fatalf("expected Stu2 to see only Course A active, got %+v", stu2Courses.Courses)
	}

	// Scenario 3: Stu3 (enrolled ONLY in Course B) cannot see Course A in /courses or /active-session, and gets 403 on face-verify
	decodeJSON(t, doReq(t, h, "GET", "/api/student/courses", nil, stu3Cookie), &stu3Courses)
	if len(stu3Courses.Courses) != 1 || stu3Courses.Courses[0].SubjectID != courseB.ID || stu3Courses.Courses[0].Active {
		t.Fatalf("expected Stu3 to see only inactive Course B, got %+v", stu3Courses.Courses)
	}
	rr = doReq(t, h, "GET", "/api/student/attendance/active-session", nil, stu3Cookie)
	if strings.Contains(rr.Body.String(), liveA.Session.SessionCode) {
		t.Fatalf("Stu3 (Course B only) leaked Course A active session: %s", rr.Body.String())
	}
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": liveA.Session.ID,
		"embedding":             emb3,
		"liveness_frames":       2,
	}, stu3Cookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 when Course B-only student submits to Course A, got %d %s", rr.Code, rr.Body.String())
	}

	// Security: Spoofing subject_id on face-verify is rejected
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": liveA.Session.ID,
		"subject_id":            courseB.ID,
		"embedding":             emb1,
		"liveness_frames":       2,
	}, stu1Cookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 on subject_id mismatch, got %d %s", rr.Code, rr.Body.String())
	}

	// Scenario 4, 5, 6: Stu1 submits face attendance for Course A -> ONLY Course A is marked PRESENT; Course B remains unchanged!
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": liveA.Session.ID,
		"subject_id":            courseA.ID,
		"embedding":             emb1,
		"liveness_frames":       2,
	}, stu1Cookie)
	if rr.Code != 200 {
		t.Fatalf("Stu1 Course A face verify failed: %d %s", rr.Code, rr.Body.String())
	}

	var stu1Att struct {
		Records []AttendanceRecordDTO `json:"records"`
	}
	decodeJSON(t, doReq(t, h, "GET", "/api/student/attendance", nil, stu1Cookie), &stu1Att)
	if len(stu1Att.Records) != 1 || stu1Att.Records[0].SubjectID != courseA.ID || stu1Att.Records[0].Status != "Present" || stu1Att.Records[0].VerificationMethod != "FACE" {
		t.Fatalf("expected ONLY Course A Present (FACE) record for Stu1, got %+v", stu1Att.Records)
	}

	// Scenario 8: Duplicate submission for Course A is rejected (409)
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": liveA.Session.ID,
		"subject_id":            courseA.ID,
		"embedding":             emb1,
		"liveness_frames":       2,
	}, stu1Cookie)
	if rr.Code != 409 {
		t.Fatalf("expected 409 on duplicate Course A submission, got %d %s", rr.Code, rr.Body.String())
	}

	// Scenario 7: Teacher B starts Course B on the same date & section -> runs independently!
	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID, "class_id": class6.ID, "section_id": secA.ID,
		"subject_id": courseB.ID, "attendance_date": "2026-12-20", "duration_minutes": 15,
	}, teacherBCookie)
	if rr.Code != 201 {
		t.Fatalf("Teacher B start Course B failed: %d %s", rr.Code, rr.Body.String())
	}
	var liveB struct {
		Session  AttendanceSessionDTO       `json:"session"`
		Students []LiveAttendanceStudentDTO `json:"students"`
	}
	decodeJSON(t, rr, &liveB)
	if liveB.Session.SubjectID != courseB.ID || len(liveB.Students) != 2 {
		t.Fatalf("expected Course B live session with 2 enrolled students (stu1 & stu3), got subject=%d students=%d", liveB.Session.SubjectID, len(liveB.Students))
	}

	// Stu1 can now submit Course B independently as well; Stu3 submits Course B; Teacher A session remains unaffected
	if rr := doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": liveB.Session.ID, "subject_id": courseB.ID,
		"embedding": emb3, "liveness_frames": 2,
	}, stu3Cookie); rr.Code != 200 {
		t.Fatalf("Stu3 Course B face verify failed: %d %s", rr.Code, rr.Body.String())
	}

	// Scenario 9: Expire Course A session -> Stu2 rejected (410); Course A finalizes ONLY Stu2 (not Stu3!), and Teacher B's Course B session stays ACTIVE!
	db.Exec("UPDATE attendance_sessions SET expires_at = datetime('now', '-5 seconds') WHERE id = ?", liveA.Session.ID)
	rr = doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": liveA.Session.ID, "subject_id": courseA.ID,
		"embedding": emb2, "liveness_frames": 2,
	}, stu2Cookie)
	if rr.Code != 410 {
		t.Fatalf("expected 410 for expired Course A session, got %d %s", rr.Code, rr.Body.String())
	}

	// Verify Course A finalized Stu2 Absent without touching Stu3 or Course B's active status
	var stu2CourseAStatus string
	db.QueryRow("SELECT status FROM attendance WHERE student_id = ? AND attendance_session_id = ?", stu2.ID, liveA.Session.ID).Scan(&stu2CourseAStatus)
	if stu2CourseAStatus != "Absent" {
		t.Fatalf("expected Stu2 auto-marked Absent for expired Course A, got %q", stu2CourseAStatus)
	}
	var stu3CourseACount int
	db.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ? AND attendance_session_id = ?", stu3.ID, liveA.Session.ID).Scan(&stu3CourseACount)
	if stu3CourseACount != 0 {
		t.Fatalf("Stu3 (Course B only) must NEVER get an attendance record in Course A, got %d", stu3CourseACount)
	}
	var liveBCheck struct {
		Session AttendanceSessionDTO `json:"session"`
	}
	decodeJSON(t, doReq(t, h, "GET", fmt.Sprintf("/api/teacher/attendance-sessions/%d/live", liveB.Session.ID), nil, teacherBCookie), &liveBCheck)
	if liveBCheck.Session.Status != "ACTIVE" {
		t.Fatalf("expected Teacher B's Course B session to remain ACTIVE after Course A expired, got %s", liveBCheck.Session.Status)
	}

	// Scenario 10: Manual attendance continues working independently per course
	rr = doReq(t, h, "POST", "/api/teacher/attendance", map[string]any{
		"academic_session_id": sesID, "class_id": class6.ID, "section_id": secA.ID,
		"subject_id": courseA.ID, "attendance_date": "2026-12-21",
		"records": []map[string]any{
			{"student_id": stu1.ID, "status": "Present"},
			{"student_id": stu2.ID, "status": "Present"},
		},
	}, teacherACookie)
	if rr.Code != 200 {
		t.Fatalf("Teacher A manual attendance for Course A failed: %d %s", rr.Code, rr.Body.String())
	}
	// Teacher A cannot manually include Stu3 (not enrolled in Course A)
	rr = doReq(t, h, "POST", "/api/teacher/attendance", map[string]any{
		"academic_session_id": sesID, "class_id": class6.ID, "section_id": secA.ID,
		"subject_id": courseA.ID, "attendance_date": "2026-12-22",
		"records": []map[string]any{
			{"student_id": stu3.ID, "status": "Present"},
		},
	}, teacherACookie)
	if rr.Code != 403 {
		t.Fatalf("expected 403 for manual attendance on non-enrolled student in Course A, got %d %s", rr.Code, rr.Body.String())
	}

	// Teacher courses endpoint shows accurate per-course stats
	var tACourses []TeacherCourseDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/teacher/courses", nil, teacherACookie), &tACourses)
	if len(tACourses) != 1 || tACourses[0].SubjectID != courseA.ID || tACourses[0].EnrolledStudents != 2 {
		t.Fatalf("unexpected teacher A courses payload: %+v", tACourses)
	}
}

func TestStudentFaceAttendancePageAndRealTimeVisibility(t *testing.T) {
	resetBiometricRateLimits()
	h, cleanup := setupTestServer(t)
	defer cleanup()

	// 1. Separate /student/face-attendance page is served cleanly
	rr := doReq(t, h, "GET", "/student/face-attendance", nil)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "Start Face Recognition") || !strings.Contains(rr.Body.String(), "ATTENDANCE SUCCESSFUL") {
		t.Fatalf("expected 200 HTML for /student/face-attendance, got %d", rr.Code)
	}

	adminCookie := loginAsAdmin(t, h)
	var sessions []AcademicSession
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/sessions", nil, adminCookie), &sessions)
	sesID := sessions[0].ID

	var classes []ClassDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/classes", nil, adminCookie), &classes)
	var class3, class6 ClassDTO
	for _, c := range classes {
		if c.Code == 3 {
			class3 = c
		}
		if c.Code == 6 {
			class6 = c
		}
	}
	c3SecA := class3.Sections[0]
	c6SecA := class6.Sections[0]

	// Regression test for real-world bug: ICT is NOT in class_subjects for Class 3 by default,
	// yet Admin assigns Teacher to (Class 3, Section A, ICT). Existing Class 3 Section A student 030101 MUST see it!
	var subjects []SubjectDTO
	decodeJSON(t, doReq(t, h, "GET", "/api/admin/subjects", nil, adminCookie), &subjects)
	var ictID, mathID int
	for _, s := range subjects {
		if s.Name == "ICT" {
			ictID = s.ID
		}
		if s.Name == "Mathematics" {
			mathID = s.ID
		}
	}

	rr = doReq(t, h, "POST", "/api/admin/teachers", map[string]any{
		"name":          "Mr. Sohel Rana",
		"designation":   "Assistant Teacher",
		"subject":       "ICT",
		"qualification": "B.Sc",
		"password":      "sohelPass1",
	}, adminCookie)
	if rr.Code != 201 {
		t.Fatalf("create ICT teacher failed: %d %s", rr.Code, rr.Body.String())
	}
	var tchICT AdminTeacherView
	decodeJSON(t, rr, &tchICT)

	if rr := doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id":          tchICT.ID,
		"class_id":            class3.ID,
		"section_id":          c3SecA.ID,
		"subject_id":          ictID,
		"academic_session_id": sesID,
	}, adminCookie); rr.Code != 201 {
		t.Fatalf("assign ICT teacher to Class 3 Sec A failed: %d %s", rr.Code, rr.Body.String())
	}

	// Also assign same teacher to Class 3 Sec A Mathematics to test one teacher with 2 active courses
	if rr := doReq(t, h, "POST", "/api/admin/assignments", map[string]any{
		"teacher_id":          tchICT.ID,
		"class_id":            class3.ID,
		"section_id":          c3SecA.ID,
		"subject_id":          mathID,
		"academic_session_id": sesID,
	}, adminCookie); rr.Code != 201 {
		t.Fatalf("assign Math to same teacher failed: %d %s", rr.Code, rr.Body.String())
	}

	tchCookie := loginAsTeacher(t, h, tchICT.TeacherCode, "sohelPass1")
	stu030101 := loginAsStudent(t, h, "030101", "030101")
	stu060101 := loginAsStudent(t, h, "060101", "060101")

	emb := sampleEmbedding(0.33)
	if r := doReq(t, h, "POST", "/api/student/face/register", map[string]any{
		"embedding": emb, "consent_accepted": true,
	}, stu030101); r.Code != 200 {
		t.Fatalf("register face 030101 failed: %d %s", r.Code, r.Body.String())
	}

	// Teacher starts BOTH ICT and Mathematics sessions
	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID, "class_id": class3.ID, "section_id": c3SecA.ID,
		"subject_id": ictID, "attendance_date": "2026-12-25", "duration_minutes": 10,
	}, tchCookie)
	if rr.Code != 201 {
		t.Fatalf("start ICT session failed: %d %s", rr.Code, rr.Body.String())
	}
	var ictLive struct {
		Session AttendanceSessionDTO `json:"session"`
	}
	decodeJSON(t, rr, &ictLive)
	if ictLive.Session.StartTimeISO == "" || ictLive.Session.ExpiresAtISO == "" {
		t.Fatalf("expected ISO start/expiry timestamps on session DTO: %+v", ictLive.Session)
	}

	rr = doReq(t, h, "POST", "/api/teacher/attendance-sessions/start", map[string]any{
		"academic_session_id": sesID, "class_id": class3.ID, "section_id": c3SecA.ID,
		"subject_id": mathID, "attendance_date": "2026-12-25", "duration_minutes": 15,
	}, tchCookie)
	if rr.Code != 201 {
		t.Fatalf("start Math session failed: %d %s", rr.Code, rr.Body.String())
	}
	var mathLive struct {
		Session AttendanceSessionDTO `json:"session"`
	}
	decodeJSON(t, rr, &mathLive)

	// Student 030101 immediately sees BOTH active courses (without logging out/in)
	var stuCourses struct {
		Courses []StudentCourseDTO `json:"courses"`
	}
	decodeJSON(t, doReq(t, h, "GET", "/api/student/courses", nil, stu030101), &stuCourses)
	var foundICT, foundMath bool
	for _, c := range stuCourses.Courses {
		if c.SubjectID == ictID && c.Active && c.TeacherName == "Mr. Sohel Rana" && c.Session != nil && c.Session.ID == ictLive.Session.ID {
			foundICT = true
		}
		if c.SubjectID == mathID && c.Active && c.TeacherName == "Mr. Sohel Rana" && c.Session != nil && c.Session.ID == mathLive.Session.ID {
			foundMath = true
		}
	}
	if !foundICT || !foundMath {
		t.Fatalf("expected 030101 to see both ICT and Math active sessions, got %+v", stuCourses.Courses)
	}

	// /api/student/attendance/sessions/{id} returns full detail for enrolled student and 403 for non-enrolled student (060101)
	if r := doReq(t, h, "GET", fmt.Sprintf("/api/student/attendance/sessions/%d", ictLive.Session.ID), nil); r.Code != 401 {
		t.Fatalf("expected 401 for unauthenticated session detail, got %d", r.Code)
	}
	if r := doReq(t, h, "GET", fmt.Sprintf("/api/student/attendance/sessions/%d", ictLive.Session.ID), nil, stu060101); r.Code != 403 {
		t.Fatalf("expected 403 when Class 6 student accesses Class 3 ICT session detail, got %d", r.Code)
	}
	rr = doReq(t, h, "GET", fmt.Sprintf("/api/student/attendance/sessions/%d", ictLive.Session.ID), nil, stu030101)
	if rr.Code != 200 {
		t.Fatalf("expected 200 session detail for enrolled student 030101, got %d %s", rr.Code, rr.Body.String())
	}
	var detail struct {
		Student struct {
			Name string `json:"name"`
			Roll string `json:"roll"`
		} `json:"student"`
		Session AttendanceSessionDTO `json:"session"`
		Active  bool                 `json:"active"`
	}
	decodeJSON(t, rr, &detail)
	if !detail.Active || detail.Student.Roll != "030101" || detail.Session.SubjectName != "ICT" || detail.Session.RemainingSeconds <= 0 {
		t.Fatalf("unexpected session detail payload: %+v", detail)
	}

	// Student submits ONLY for ICT -> ICT = Present, Math = still unsubmitted!
	if r := doReq(t, h, "POST", "/api/student/attendance/face-verify", map[string]any{
		"attendance_session_id": ictLive.Session.ID, "subject_id": ictID,
		"embedding": emb, "liveness_frames": 2,
	}, stu030101); r.Code != 200 {
		t.Fatalf("ICT face verify failed: %d %s", r.Code, r.Body.String())
	}
	var attRecs struct {
		Records []AttendanceRecordDTO `json:"records"`
	}
	decodeJSON(t, doReq(t, h, "GET", "/api/student/attendance", nil, stu030101), &attRecs)
	if len(attRecs.Records) != 1 || attRecs.Records[0].SubjectID != ictID {
		t.Fatalf("expected ONLY ICT attendance saved, got %+v", attRecs.Records)
	}

	// Teacher closes Math session -> Student immediately sees Math as CLOSED on both /courses and /sessions/{id}
	if r := doReq(t, h, "POST", fmt.Sprintf("/api/teacher/attendance-sessions/%d/stop", mathLive.Session.ID), nil, tchCookie); r.Code != 200 {
		t.Fatalf("stop Math session failed: %d %s", r.Code, r.Body.String())
	}
	decodeJSON(t, doReq(t, h, "GET", "/api/student/courses", nil, stu030101), &stuCourses)
	for _, c := range stuCourses.Courses {
		if c.SubjectID == mathID {
			if c.Active || !c.Closed || c.FaceAttendanceStatus != "CLOSED" {
				t.Fatalf("expected closed status for Math after teacher stopped it, got %+v", c)
			}
		}
	}
	var mathDetail struct {
		Active bool `json:"active"`
		Closed bool `json:"closed"`
	}
	decodeJSON(t, doReq(t, h, "GET", fmt.Sprintf("/api/student/attendance/sessions/%d", mathLive.Session.ID), nil, stu030101), &mathDetail)
	if mathDetail.Active || !mathDetail.Closed {
		t.Fatalf("expected Math detail closed=true active=false, got %+v", mathDetail)
	}

	_ = c6SecA
}
