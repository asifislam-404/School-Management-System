package main

import (
	"net/http"

	"school/backend/internal/handlers"
	"school/backend/internal/middleware"
	"school/backend/models"
	"school/frontend"
)

func newRouter(api handlers.API) *http.ServeMux {
	mux := http.NewServeMux()
	protect := func(handler http.HandlerFunc, roles ...string) http.Handler {
		return middleware.Authenticate(api.JWTSecret, middleware.RequireRoles(roles...)(middleware.RequireActiveStudent(api.DB, handler)))
	}
	protectAdmission := func(handler http.HandlerFunc) http.Handler {
		return middleware.Authenticate(api.JWTSecret, middleware.RequireRolesWithMessage(middleware.AdmissionAccessError, models.Admin)(handler))
	}
	mux.HandleFunc("POST /api/auth/login", api.Login)
	mux.Handle("GET /api/auth/me", protect(api.Me, models.SuperAdmin, models.Admin, models.Teacher, models.Student, models.Guardian))
	mux.Handle("POST /api/admin/sub-admins", protect(api.Accounts(models.Admin), models.SuperAdmin))
	mux.Handle("GET /api/admin/users", protect(api.ListUsers, models.SuperAdmin, models.Admin))
	academicAdmins := []string{models.SuperAdmin, models.Admin}
	allRoles := []string{models.SuperAdmin, models.Admin, models.Teacher, models.Student}
	resources := map[string]http.HandlerFunc{
		"classes":     api.Catalog("classes"),
		"sections":    api.Catalog("sections"),
		"subjects":    api.Catalog("subjects"),
		"teachers":    api.Accounts(models.Teacher),
		"enrollments": api.Enrollments,
	}
	for resource, handler := range resources {
		path := "/api/" + resource
		mux.Handle("GET "+path, protect(handler, academicAdmins...))
		mux.Handle("POST "+path, protect(handler, academicAdmins...))
		mux.Handle("PUT "+path+"/{id}", protect(handler, academicAdmins...))
		mux.Handle("DELETE "+path+"/{id}", protect(handler, academicAdmins...))
	}
	mux.Handle("GET /api/students", protect(api.Students, academicAdmins...))
	mux.Handle("POST /api/admin/students/admission", protectAdmission(api.CreateAdmission))
	mux.Handle("GET /api/admin/students/admissions", protectAdmission(api.AdmissionRecords))
	mux.Handle("GET /api/admin/students/admissions/{id}", protectAdmission(api.StudentAdmission))
	mux.Handle("PUT /api/admin/students/admissions/{id}", protectAdmission(api.StudentAdmission))
	mux.Handle("PATCH /api/admin/students/admissions/{id}/status", protectAdmission(api.ChangeAdmissionStatus))
	mux.Handle("POST /api/students", protectAdmission(api.CreateAdmission))
	mux.Handle("GET /api/students/{id}", protectAdmission(api.StudentAdmission))
	mux.Handle("PUT /api/students/{id}", protectAdmission(api.StudentAdmission))
	mux.Handle("PATCH /api/students/{id}/status", protectAdmission(api.ChangeAdmissionStatus))
	mux.Handle("DELETE /api/students/{id}", protectAdmission(api.Accounts(models.Student)))
	mux.Handle("GET /api/allocations", protect(api.Allocations, academicAdmins...))
	mux.Handle("POST /api/allocations", protect(api.Allocations, academicAdmins...))
	mux.Handle("GET /api/subjects/by-class", protect(api.SubjectsByClass, models.SuperAdmin, models.Admin, models.Teacher, models.Student, models.Guardian))
	mux.Handle("GET /api/admin/class-subjects", protect(api.ClassSubjects, academicAdmins...))
	mux.Handle("POST /api/admin/class-subjects", protect(api.ClassSubjects, academicAdmins...))
	mux.Handle("DELETE /api/admin/class-subjects/{id}", protect(api.ClassSubjects, academicAdmins...))
	mux.Handle("GET /api/teacher/allocations", protect(api.TeacherAllocations, models.Teacher))
	mux.Handle("GET /api/notes", protect(api.Notes, allRoles...))
	mux.Handle("POST /api/notes", protect(api.UploadNote, models.Teacher))
	mux.Handle("GET /api/notes/{id}/download", protect(api.DownloadNote, allRoles...))
	mux.Handle("POST /api/face-profiles", protect(api.FaceProfile, academicAdmins...))
	mux.Handle("GET /api/attendance/roster/{id}", protect(api.AttendanceRoster, models.Teacher))
	mux.Handle("POST /api/attendance", protect(api.RecordAttendance, models.Teacher))
	mux.Handle("GET /api/assessments", protect(api.Assessments, models.Teacher, models.Student))
	mux.Handle("POST /api/assessments", protect(api.Assessments, models.Teacher))
	mux.Handle("GET /api/assessments/{id}", protect(api.TakeAssessment, models.Student))
	mux.Handle("POST /api/assessments/{id}", protect(api.TakeAssessment, models.Student))
	mux.Handle("GET /api/assessments/{id}/submissions", protect(api.Submissions, models.Teacher))
	mux.Handle("PUT /api/submissions/{id}/grade", protect(api.Submissions, models.Teacher))
	mux.Handle("GET /api/fees", protect(api.Fees, models.SuperAdmin, models.Admin, models.Student))
	mux.Handle("POST /api/fees", protect(api.Fees, academicAdmins...))
	mux.Handle("GET /api/receipts", protect(api.CashReceipts, models.SuperAdmin, models.Admin, models.Student))
	mux.Handle("POST /api/receipts", protect(api.CashReceipts, academicAdmins...))
	mux.Handle("GET /api/student/attendance", protect(api.StudentAttendance, models.Student))
	mux.Handle("GET /api/student/profile", protect(api.StudentProfile, models.Student))
	mux.Handle("GET /api/student/subjects", protect(api.MySubjects, models.Student))
	mux.Handle("PUT /api/student/password", protect(api.ChangePassword, models.Student))
	mux.Handle("GET /api/routine", protect(api.Routine, models.SuperAdmin, models.Admin, models.Student))
	mux.Handle("POST /api/routine", protect(api.Routine, academicAdmins...))
	mux.Handle("DELETE /api/routine/{id}", protect(api.Routine, academicAdmins...))
	mux.Handle("GET /api/notices", protect(api.Notices, models.SuperAdmin, models.Admin, models.Student))
	mux.Handle("POST /api/notices", protect(api.Notices, academicAdmins...))
	mux.Handle("DELETE /api/notices/{id}", protect(api.Notices, academicAdmins...))
	mux.Handle("GET /api/homework", protect(api.Homework, models.Teacher, models.Student))
	mux.Handle("POST /api/homework", protect(api.Homework, models.Teacher))
	mux.Handle("POST /api/homework/{id}/submit", protect(api.SubmitHomework, models.Student))
	mux.Handle("GET /api/homework/{id}/submissions", protect(api.HomeworkReview, models.Teacher))
	mux.Handle("PUT /api/homework/submissions/{id}/feedback", protect(api.HomeworkReview, models.Teacher))
	mux.Handle("GET /api/homework-files/{id}", protect(api.HomeworkFile, models.Teacher, models.Student))
	mux.Handle("GET /api/report-roster/{id}", protect(api.PortalRoster, models.Teacher))
	mux.Handle("GET /api/report-marks", protect(api.ReportMarks, models.Teacher, models.Student))
	mux.Handle("POST /api/report-marks", protect(api.ReportMarks, models.Teacher))
	mux.Handle("GET /api/attendance-sessions", protect(api.AttendanceSessions, models.Teacher))
	mux.Handle("POST /api/attendance-sessions", protect(api.AttendanceSessions, models.Teacher))
	mux.Handle("GET /api/attendance-sessions/{id}/roster", protect(api.SessionRoster, models.Teacher))
	mux.Handle("PUT /api/attendance-sessions/{id}/close", protect(api.CloseSession, models.Teacher))
	mux.Handle("PUT /api/attendance-sessions/{id}/mark", protect(api.MarkSession, models.Teacher))
	mux.Handle("GET /api/attendance-sessions/{id}/corrections", protect(api.AttendanceCorrections, models.Teacher))
	mux.Handle("GET /api/academic-years", protect(api.AcademicYears, academicAdmins...))
	mux.Handle("POST /api/academic-years", protect(api.AcademicYears, academicAdmins...))
	mux.Handle("GET /api/promotions", protect(api.Promotions, academicAdmins...))
	mux.Handle("POST /api/promotions", protect(api.Promotions, academicAdmins...))
	mux.Handle("GET /api/guardians", protect(api.Accounts(models.Guardian), academicAdmins...))
	mux.Handle("POST /api/guardians", protect(api.Accounts(models.Guardian), academicAdmins...))
	mux.Handle("GET /api/guardian-links", protect(api.GuardianLinks, academicAdmins...))
	mux.Handle("POST /api/guardian-links", protect(api.GuardianLinks, academicAdmins...))
	mux.Handle("DELETE /api/guardian-links", protect(api.GuardianLinks, academicAdmins...))
	mux.Handle("GET /api/guardian/children", protect(api.GuardianLinks, models.Guardian))
	mux.Handle("GET /api/guardian/children/{student}/attendance", protect(api.GuardianView(api.StudentAttendance), models.Guardian))
	mux.Handle("GET /api/guardian/children/{student}/results", protect(api.GuardianView(api.ReportMarks), models.Guardian))
	mux.Handle("GET /api/guardian/children/{student}/homework", protect(api.GuardianView(api.Homework), models.Guardian))
	mux.Handle("GET /api/guardian/children/{student}/fees", protect(api.GuardianView(api.Fees), models.Guardian))
	mux.Handle("GET /api/student/notifications", protect(api.Notifications, models.Student))
	mux.Handle("GET /api/admin/reports/attendance", protect(api.AdminReport("attendance"), academicAdmins...))
	mux.Handle("GET /api/admin/reports/cash", protect(api.AdminReport("cash"), academicAdmins...))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		middleware.Write(w, http.StatusNotFound, nil, "API route not found")
	})
	registerDashboard(mux, api.JWTSecret)
	assets := http.FileServer(http.FS(frontend.Files))
	mux.Handle("GET /css/", assets)
	mux.Handle("GET /js/app.js", assets)
	mux.Handle("GET /vendor/face-api/", assets)

	return mux
}
