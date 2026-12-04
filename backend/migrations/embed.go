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
