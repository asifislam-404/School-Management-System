package main

import "sort"

// Marksheet types and the code that turns raw marks into grades, GPA and class position.

type SubjectResult struct {
	Subject  string  `json:"subject"`
	Obtained int     `json:"obtained"`
	Grade    string  `json:"grade"`
	Point    float64 `json:"point"`
}

type ExamResult struct {
	ExamID     int             `json:"exam_id"`
	Exam       string          `json:"exam"`
	Held       string          `json:"held"`
	Subjects   []SubjectResult `json:"subjects"`
	Total      int             `json:"total"`
	FullMarks  int             `json:"full_marks"`
	Percentage float64         `json:"percentage"`
	GPA        float64         `json:"gpa"`
	Grade      string          `json:"grade"`
	Passed     bool            `json:"passed"`
	Position   int             `json:"position"` // merit position in the class (1 = first)
	ClassSize  int             `json:"class_size"`
}

// examResults builds the marksheets for one student, newest exam first.
func examResults(studentID, class int) ([]ExamResult, error) {
	rows, err := db.Query(`SELECT e.id, e.name, e.held, m.subject, m.obtained
		FROM marks m JOIN exams e ON e.id = m.exam_id
		WHERE m.student_id = ? ORDER BY e.id DESC`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byExam := map[int]*ExamResult{}
	order := []int{}
	for rows.Next() {
		var examID, obtained int
		var exam, held, subject string
		rows.Scan(&examID, &exam, &held, &subject, &obtained)
		if byExam[examID] == nil {
			byExam[examID] = &ExamResult{ExamID: examID, Exam: exam, Held: held}
			order = append(order, examID)
		}
		grade, point := gradeFor(obtained)
		byExam[examID].Subjects = append(byExam[examID].Subjects, SubjectResult{subject, obtained, grade, point})
	}
	rows.Close() // close before running more queries below

	// keep subjects in the usual school order
	subjectOrder := map[string]int{}
	for i, s := range subjectsFor(class) {
		subjectOrder[s] = i
	}

	results := []ExamResult{}
	for _, id := range order {
		e := byExam[id]
		sort.SliceStable(e.Subjects, func(a, b int) bool {
			return subjectOrder[e.Subjects[a].Subject] < subjectOrder[e.Subjects[b].Subject]
		})
		finish(e)
		e.Position, e.ClassSize = classPosition(studentID, class, id)
		results = append(results, *e)
	}
	return results, nil
}

// finish adds up total, percentage, GPA and pass/fail. One F means GPA 0.00.
func finish(e *ExamResult) {
	sum := 0.0
	e.Passed = true
	for _, s := range e.Subjects {
		e.Total += s.Obtained
		e.FullMarks += 100
		sum += s.Point
		if s.Grade == "F" {
			e.Passed = false
		}
	}
	if len(e.Subjects) > 0 {
		e.Percentage = round2(float64(e.Total) * 100 / float64(e.FullMarks))
		e.GPA = round2(sum / float64(len(e.Subjects)))
	}
	if !e.Passed {
		e.GPA = 0
	}
	e.Grade = gradeForGPA(e.GPA)
}

// studentGPA returns the GPA of one exam for one student (used in lists and charts).
func studentGPA(studentID, examID int) (float64, bool) {
	rows, err := db.Query("SELECT obtained FROM marks WHERE student_id = ? AND exam_id = ?", studentID, examID)
	if err != nil {
		return 0, false
	}
	defer rows.Close()
	e := ExamResult{}
	for rows.Next() {
		var m int
		rows.Scan(&m)
		g, p := gradeFor(m)
		e.Subjects = append(e.Subjects, SubjectResult{Obtained: m, Grade: g, Point: p})
	}
	if len(e.Subjects) == 0 {
		return 0, false
	}
	finish(&e)
	return e.GPA, true
}

// classPosition ranks the class by GPA, then total marks.
func classPosition(studentID, class, examID int) (int, int) {
	rows, err := db.Query(`SELECT s.id, COALESCE(SUM(m.obtained), 0) FROM students s
		LEFT JOIN marks m ON m.student_id = s.id AND m.exam_id = ?
		WHERE s.class = ? GROUP BY s.id`, examID, class)
	if err != nil {
		return 0, 0
	}
	type entry struct {
		id, total int
		gpa       float64
	}
	list := []entry{}
	for rows.Next() {
		var e entry
		rows.Scan(&e.id, &e.total)
		list = append(list, e)
	}
	rows.Close()
	for i := range list {
		list[i].gpa, _ = studentGPA(list[i].id, examID)
	}
	sort.Slice(list, func(a, b int) bool {
		if list[a].gpa != list[b].gpa {
			return list[a].gpa > list[b].gpa
		}
		return list[a].total > list[b].total
	})
	for i, e := range list {
		if e.id == studentID {
			return i + 1, len(list)
		}
	}
	return 0, len(list)
}

func latestExamID() int {
	var id int
	db.QueryRow("SELECT COALESCE(MAX(id), 0) FROM exams").Scan(&id)
	return id
}

// subjectsFor returns the subjects a class studies (configured in class_subjects or default).
func subjectsFor(class int) []string {
	if db != nil {
		rows, err := db.Query(`SELECT sub.name
			FROM class_subjects cs
			JOIN classes c ON c.id = cs.class_id
			JOIN subjects sub ON sub.id = cs.subject_id
			WHERE c.code = ?
			ORDER BY sub.id`, class)
		if err == nil {
			defer rows.Close()
			var list []string
			for rows.Next() {
				var name string
				if rows.Scan(&name) == nil && name != "" {
					list = append(list, name)
				}
			}
			if len(list) > 0 {
				return list
			}
		}
	}
	return defaultSubjectsFor(class)
}

func defaultSubjectsFor(class int) []string {
	switch {
	case class <= 5:
		return []string{"Bangla", "English", "Mathematics", "Science", "Bangladesh & Global Studies", "Religion & Moral Education"}
	case class <= 8:
		return []string{"Bangla", "English", "Mathematics", "Science", "Bangladesh & Global Studies", "ICT", "Religion & Moral Education"}
	default:
		return []string{"Bangla", "English", "Mathematics", "Physics", "Chemistry", "Biology", "ICT", "Religion & Moral Education"}
	}
}
