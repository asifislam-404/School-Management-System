package models

import (
	"strconv"
	"strings"
)

const Student = "STUDENT"

const (
	AdmissionPending        = "PENDING"
	AdmissionApproved       = "APPROVED"
	AdmissionRejected       = "REJECTED"
	DefaultAdmissionSession = "2026–2027"
	DefaultAdmissionYear    = 2027
)

const (
	GroupScience  = "Science"
	GroupArts     = "Arts"
	GroupCommerce = "Commerce"
)

func ValidAcademicGroup(group string) bool {
	return group == GroupScience || group == GroupArts || group == GroupCommerce
}

func ValidAdmissionSection(section string) bool {
	return section == "A" || section == "B" || section == "C"
}

// AdmissionGroupCode keeps admission wording compatible with the subject catalog.
func AdmissionGroupCode(group string) string {
	switch group {
	case "Humanities":
		return GroupArts
	case "Business Studies":
		return GroupCommerce
	default:
		return group
	}
}

func AdmissionGroupLabel(group string) string {
	switch group {
	case GroupArts:
		return "Humanities"
	case GroupCommerce:
		return "Business Studies"
	default:
		return group
	}
}

func ValidAdmissionStatus(status string) bool {
	return status == AdmissionPending || status == AdmissionApproved || status == AdmissionRejected
}

// AdmissionGrade matches the grade number used in names like Class 1 or 1.
func AdmissionGrade(className string) int {
	name := strings.ToLower(strings.TrimSpace(className))
	grade, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(name, "class ")))
	if grade < 1 || grade > 10 {
		return 0
	}
	return grade
}
