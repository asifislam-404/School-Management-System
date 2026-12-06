package models

const Teacher = "TEACHER"

const (
	TeacherActive  = "ACTIVE"
	TeacherOnLeave = "ON_LEAVE"
)

func ValidTeacherStatus(status string) bool {
	return status == TeacherActive || status == TeacherOnLeave
}
