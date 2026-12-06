package migrations

import _ "embed"

//go:embed 001_init.sql
var InitialSchema string

//go:embed 002_academic_and_notes.sql
var AcademicSchema string

//go:embed 003_attendance_grading_fees.sql
var SchoolModulesSchema string

//go:embed 004_student_portal.sql
var StudentPortalSchema string

//go:embed 005_school_operations.sql
var SchoolOperationsSchema string

//go:embed 006_student_registration.sql
var StudentRegistrationSchema string

//go:embed 007_student_admissions.sql
var StudentAdmissionsSchema string

//go:embed 008_account_ids.sql
var AccountIDsSchema string

//go:embed 009_teacher_details.sql
var TeacherDetailsSchema string

//go:embed 010_teacher_subject.sql
var TeacherSubjectSchema string

//go:embed 011_admission_management.sql
var AdmissionManagementSchema string

//go:embed 012_class_and_teacher_subjects.sql
var ClassAndTeacherSubjectsSchema string

//go:embed 013_standardize_admission_groups.sql
var StandardizeAdmissionGroups string
