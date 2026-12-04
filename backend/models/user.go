package models

import "time"

const Guardian = "GUARDIAN"

func ValidRole(role string) bool {
	switch role {
	case SuperAdmin, Admin, Teacher, Student, Guardian:
		return true
	default:
		return false
	}
}

type User struct {
	ID        uint64    `json:"id"`
	FullName  string    `json:"full_name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}
