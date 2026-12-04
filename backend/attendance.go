package main

import "school/backend/models"

func (s screen) teacherAttendance() {
	allocation := s.id("allocation_id")
	id := s.id("id")
	sessions := s.list(query("attendance-sessions", "allocation_id", allocation))
	t := table("Attendance sessions", []string{"Date", "Allocation", "Session", "Action"}, sessions, "school_date", "allocation_id")
	available := s.list("teacher/allocations")
	selectAllocation := preset(allocationsField(available), allocation)
	t.Forms = []form{filter("attendance", "Filter sessions", optional(selectAllocation)),
		postForm("start", "Start today's class", selectAllocation)}
	for i, item := range sessions {
		status := "Open"
		if item.value("closed_at") != "" {
			status = "Closed"
		}
		t.Rows[i].Cells = append(t.Rows[i].Cells, status)
		t.Rows[i].Links = []link{{"Open session", dashboardURL("attendance", "id", item.id(), "allocation_id", item.value("allocation_id"))}}
	}
	s.add(t)
	if id == "" {
		return
	}
	var current record
	for _, item := range sessions {
		if item.id() == id {
			current = item
			break
		}
	}
	if current == nil {
		return
	}
	data := s.list("attendance-sessions/" + id + "/roster")
	formID := []field{hidden("id", id), hidden("_detail", id)}
	r := table("Session roster · "+current.value("school_date"), []string{"Student", "Roll", "Status"}, data, "full_name", "roll_no", "status")
	if current.value("closed_at") == "" {
		for i, item := range data {
			if item.value("status") == models.Absent {
				r.Rows[i].Cells[2] = "Unmarked"
			}
		}
		r.Camera = true
		r.CameraID = id
		r.Forms = append(r.Forms, postForm("close", "End class", formID...))
	}
	if len(data) > 0 {
		r.Forms = append(r.Forms, postForm("correct", "Save attendance correction", append(formID,
			choicesBy("student_id", "Student", data, "student_id", "full_name", "roll_no"), options("status", "Status",
				option{models.Present, "Present"}, option{models.Late, "Late"}, option{models.Absent, "Absent"}), input("reason", "Reason", "text"))...))
	}
	s.add(r, table("Correction history", []string{"Student", "Old status", "New status", "Reason", "Time"},
		s.list("attendance-sessions/"+id+"/corrections"), "full_name", "old_status", "new_status", "reason", "created_at"))
}
