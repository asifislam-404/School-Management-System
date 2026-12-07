package main

import (
	"database/sql"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"time"
)

// Terasree Kali Narayan Institution — school website, student records, teacher & attendance management
// Run it with:  cd backend && go run .   then open http://localhost:8080

var db *sql.DB

func newRouter(frontendDir string) http.Handler {
	mux := http.NewServeMux()

	// public
	mux.HandleFunc("GET /api/overview", overview)
	mux.HandleFunc("POST /api/visitors", visitors)
	mux.HandleFunc("GET /api/teachers", listTeachers)
	mux.HandleFunc("GET /api/notices", listNotices)
	mux.HandleFunc("POST /api/admissions", addAdmission)
	mux.HandleFunc("POST /api/messages", addMessage)
	mux.HandleFunc("GET /api/results/{roll}", publicResult)
	mux.HandleFunc("GET /api/sessions", listSessions)

	// admin login
	mux.HandleFunc("POST /api/login", login)
	mux.HandleFunc("POST /api/logout", logout)
	mux.HandleFunc("GET /api/me", me)

	// student portal (each student sees only their own details, attendance and results)
	mux.HandleFunc("POST /api/student/login", studentLogin)
	mux.HandleFunc("POST /api/student/logout", studentLogout)
	mux.HandleFunc("GET /api/student/me", studentMe)
	mux.HandleFunc("POST /api/student/password", changeStudentPassword)
	mux.HandleFunc("GET /api/student/attendance", studentAttendance)
	mux.HandleFunc("GET /api/student/courses", studentCourses)
	mux.HandleFunc("GET /api/student/results", studentResults)
	mux.HandleFunc("GET /api/student/face/status", studentFaceStatus)
	mux.HandleFunc("POST /api/student/face/register", studentFaceRegister)
	mux.HandleFunc("PUT /api/student/face", studentFaceUpdate)
	mux.HandleFunc("DELETE /api/student/face", studentFaceDelete)
	mux.HandleFunc("POST /api/student/face/withdraw-consent", studentFaceWithdrawConsent)
	mux.HandleFunc("POST /api/student/face/deletion-request", studentFaceDeletionRequest)
	mux.HandleFunc("GET /api/student/attendance/active-session", studentActiveAttendanceSession)
	mux.HandleFunc("GET /api/student/attendance/sessions/{id}", studentAttendanceSessionDetail)
	mux.HandleFunc("POST /api/student/attendance/face-verify", studentSubmitFaceAttendance)

	// teacher portal (each teacher accesses only assigned classes, sections and subjects)
	mux.HandleFunc("POST /api/teacher/login", teacherLogin)
	mux.HandleFunc("POST /api/teacher/logout", teacherLogout)
	mux.HandleFunc("GET /api/teacher/me", teacherOnly(teacherMe))
	mux.HandleFunc("POST /api/teacher/password", teacherOnly(changeTeacherPassword))
	mux.HandleFunc("GET /api/teacher/assignments", teacherOnly(teacherListAssignments))
	mux.HandleFunc("GET /api/teacher/courses", teacherOnly(teacherListCourses))
	mux.HandleFunc("GET /api/teacher/students", teacherOnly(teacherListStudents))
	mux.HandleFunc("GET /api/teacher/attendance", teacherOnly(teacherGetAttendance))
	mux.HandleFunc("POST /api/teacher/attendance", teacherOnly(teacherSubmitAttendance))
	mux.HandleFunc("PUT /api/teacher/attendance", teacherOnly(teacherUpdateAttendance))
	mux.HandleFunc("GET /api/teacher/attendance/reports", teacherOnly(teacherAttendanceReports))
	mux.HandleFunc("GET /api/teacher/attendance/edit-history", teacherOnly(teacherAttendanceEditHistory))
	mux.HandleFunc("GET /api/teacher/attendance-sessions", teacherOnly(teacherListAttendanceSessions))
	mux.HandleFunc("POST /api/teacher/attendance-sessions/start", teacherOnly(teacherStartAttendanceSession))
	mux.HandleFunc("POST /api/teacher/attendance/start", teacherOnly(teacherStartAttendanceSession))
	mux.HandleFunc("POST /api/teacher/attendance/stop", teacherOnly(teacherStopAttendanceSessionByBody))
	mux.HandleFunc("GET /api/teacher/attendance/session/{id}", teacherOnly(teacherGetLiveAttendanceSession))
	mux.HandleFunc("POST /api/teacher/attendance-sessions/{id}/pause", teacherOnly(teacherPauseAttendanceSession))
	mux.HandleFunc("POST /api/teacher/attendance-sessions/{id}/resume", teacherOnly(teacherResumeAttendanceSession))
	mux.HandleFunc("POST /api/teacher/attendance-sessions/{id}/stop", teacherOnly(teacherStopAttendanceSession))
	mux.HandleFunc("POST /api/teacher/attendance-sessions/{id}/finalize", teacherOnly(teacherFinalizeAttendanceSession))
	mux.HandleFunc("GET /api/teacher/attendance-sessions/{id}/live", teacherOnly(teacherGetLiveAttendanceSession))
	mux.HandleFunc("POST /api/teacher/attendance-sessions/{id}/manual-verify", teacherOnly(teacherManualVerifyInSession))
	mux.HandleFunc("GET /api/teacher/examinations", teacherOnly(teacherListExaminations))
	mux.HandleFunc("GET /api/teacher/marks", teacherOnly(teacherGetMarksSheet))
	mux.HandleFunc("POST /api/teacher/marks", teacherOnly(teacherSaveMarks))
	mux.HandleFunc("PUT /api/teacher/marks", teacherOnly(teacherSaveMarks))

	// existing student & office management (admin only)
	mux.HandleFunc("GET /api/dashboard", adminOnly(dashboard))
	mux.HandleFunc("GET /api/exams", adminOnly(listExams))
	mux.HandleFunc("GET /api/students", adminOnly(listStudents))
	mux.HandleFunc("POST /api/students", adminOnly(addStudent))
	mux.HandleFunc("GET /api/students/{roll}", adminOnly(getStudent))
	mux.HandleFunc("PUT /api/students/{roll}", adminOnly(updateStudent))
	mux.HandleFunc("DELETE /api/students/{roll}", adminOnly(deleteStudent))
	mux.HandleFunc("PUT /api/students/{roll}/marks", adminOnly(saveMarks))
	mux.HandleFunc("GET /api/inbox", adminOnly(inbox))
	mux.HandleFunc("POST /api/notices", adminOnly(addNotice))
	mux.HandleFunc("DELETE /api/notices/{id}", adminOnly(deleteNotice))

	// admin academic, teacher, class/section, attendance & examination management
	mux.HandleFunc("GET /api/admin/sessions", adminOnly(listSessions))
	mux.HandleFunc("POST /api/admin/sessions", adminOnly(adminAddSession))
	mux.HandleFunc("PUT /api/admin/sessions/{id}", adminOnly(adminUpdateSession))
	mux.HandleFunc("DELETE /api/admin/sessions/{id}", adminOnly(adminDeleteSession))

	mux.HandleFunc("GET /api/admin/teachers", adminOnly(adminListTeachers))
	mux.HandleFunc("POST /api/admin/teachers", adminOnly(adminAddTeacher))
	mux.HandleFunc("PUT /api/admin/teachers/{id}", adminOnly(adminUpdateTeacher))
	mux.HandleFunc("PUT /api/admin/teachers/{id}/status", adminOnly(adminToggleTeacherStatus))
	mux.HandleFunc("POST /api/admin/teachers/{id}/reset-password", adminOnly(adminResetTeacherPassword))
	mux.HandleFunc("DELETE /api/admin/teachers/{id}", adminOnly(adminDeleteTeacher))
	mux.HandleFunc("GET /api/admin/teachers/{id}/assignments", adminOnly(adminGetTeacherAssignments))

	mux.HandleFunc("GET /api/admin/classes", adminOnly(adminListClasses))
	mux.HandleFunc("POST /api/admin/classes", adminOnly(adminAddClass))
	mux.HandleFunc("PUT /api/admin/classes/{id}", adminOnly(adminUpdateClass))
	mux.HandleFunc("DELETE /api/admin/classes/{id}", adminOnly(adminDeleteClass))

	mux.HandleFunc("GET /api/admin/sections", adminOnly(adminListSections))
	mux.HandleFunc("POST /api/admin/sections", adminOnly(adminAddSection))
	mux.HandleFunc("PUT /api/admin/sections/{id}", adminOnly(adminUpdateSection))
	mux.HandleFunc("DELETE /api/admin/sections/{id}", adminOnly(adminDeleteSection))

	mux.HandleFunc("GET /api/admin/subjects", adminOnly(adminListSubjects))
	mux.HandleFunc("POST /api/admin/subjects", adminOnly(adminAddSubject))
	mux.HandleFunc("PUT /api/admin/subjects/{id}", adminOnly(adminUpdateSubject))
	mux.HandleFunc("DELETE /api/admin/subjects/{id}", adminOnly(adminDeleteSubject))

	mux.HandleFunc("POST /api/admin/student-assignments", adminOnly(adminAssignStudent))
	mux.HandleFunc("GET /api/admin/student-courses", adminOnly(adminListStudentCourses))
	mux.HandleFunc("POST /api/admin/student-courses", adminOnly(adminAddStudentCourse))
	mux.HandleFunc("DELETE /api/admin/student-courses/{id}", adminOnly(adminDeleteStudentCourse))
	mux.HandleFunc("PUT /api/admin/students/{roll}/courses", adminOnly(adminSetStudentCourses))
	mux.HandleFunc("POST /api/admin/students/promote", adminOnly(adminPromoteStudents))
	mux.HandleFunc("GET /api/admin/students/next-roll", adminOnly(adminNextStudentRoll))
	mux.HandleFunc("POST /api/admin/students/{roll}/correct-roll", adminOnly(adminCorrectStudentRoll))

	mux.HandleFunc("GET /api/admin/assignments", adminOnly(adminListAssignments))
	mux.HandleFunc("POST /api/admin/assignments", adminOnly(adminAddAssignment))
	mux.HandleFunc("DELETE /api/admin/assignments/{id}", adminOnly(adminDeleteAssignment))

	mux.HandleFunc("GET /api/admin/attendance", adminOnly(adminListAttendance))
	mux.HandleFunc("PUT /api/admin/attendance", adminOnly(adminSaveAttendance))
	mux.HandleFunc("GET /api/admin/attendance/reports", adminOnly(adminAttendanceReports))
	mux.HandleFunc("GET /api/admin/settings/attendance", adminOnly(adminGetAttendanceSettings))
	mux.HandleFunc("PUT /api/admin/settings/attendance", adminOnly(adminSaveAttendanceSettings))
	mux.HandleFunc("GET /api/admin/face-attendance/overview", adminOnly(adminFaceAttendanceOverview))
	mux.HandleFunc("GET /api/admin/attendance-sessions/{id}", adminOnly(adminGetAttendanceSession))
	mux.HandleFunc("POST /api/admin/attendance-sessions/{id}/manual-verify", adminOnly(adminManualVerifyInSession))
	mux.HandleFunc("PUT /api/admin/settings/biometric", adminOnly(adminSaveBiometricSettings))
	mux.HandleFunc("POST /api/admin/biometric/deletion-requests/{id}/process", adminOnly(adminProcessDeletionRequest))
	mux.HandleFunc("POST /api/admin/biometric/purge-expired", adminOnly(adminPurgeExpiredBiometrics))
	mux.HandleFunc("GET /api/admin/audit-logs", adminOnly(adminListAuditLogs))

	mux.HandleFunc("GET /api/admin/examinations", adminOnly(adminListExaminations))
	mux.HandleFunc("POST /api/admin/examinations", adminOnly(adminAddExamination))
	mux.HandleFunc("DELETE /api/admin/examinations/{id}", adminOnly(adminDeleteExamination))
	mux.HandleFunc("GET /api/admin/examination-marks", adminOnly(adminListExaminationMarks))

	// unknown API routes get a JSON 404, everything else is the website
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { sendError(w, 404, "Not found") })
	if frontendDir != "" {
		mux.HandleFunc("GET /student/face-attendance", func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, filepath.Join(frontendDir, "student-face-attendance.html"))
		})
		mux.Handle("/", http.FileServer(http.Dir(frontendDir)))
	}
	return mux
}

func main() {
	loadEnvFile("../.env")
	loadEnvFile(".env")

	db = openDatabase(getEnv("DATABASE_PATH", "data/school.db"), getEnv("DATABASE_DIR", "../database"))
	defer db.Close()
	ensureAdmin()

	// Background ticker automatically expires and finalizes overdue face attendance sessions
	// even if no browser remains open.
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			expireOverdueAttendanceSessions()
		}
	}()

	handler := newRouter(getEnv("FRONTEND_DIR", "../frontend"))

	listener, port := listen(getEnv("PORT", "8080"))
	log.Println("==================================================================")
	log.Println("  Terasree Kali Narayan Institution website is running.")
	log.Println("  Open this address in your browser:  http://localhost:" + port)
	log.Println("==================================================================")
	server := &http.Server{Handler: logRequests(handler), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(server.Serve(listener))
}

// listen opens the port. If it is busy (usually an old copy of this server that is
// still running in the background), it tries the next ports so the new code still starts.
func listen(port string) (net.Listener, string) {
	first, err := strconv.Atoi(port)
	if err != nil {
		log.Fatal("PORT must be a number")
	}
	for p := first; p < first+20; p++ {
		l, err := net.Listen("tcp", ":"+strconv.Itoa(p))
		if err == nil {
			if p != first {
				log.Printf("NOTE: port %d is busy, most likely an OLD copy of this server is still running.", first)
				log.Printf("      This new copy uses port %d instead. Do not use http://localhost:%d (that is the old one).", p, first)
				log.Println("      To stop the old copy: restart the computer, or on Windows run:  taskkill /F /IM tkni.exe")
			}
			return l, strconv.Itoa(p)
		}
	}
	log.Fatalf("ports %d to %d are all busy", first, first+19)
	return nil, ""
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%v)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
