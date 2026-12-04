package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"school/backend/internal/middleware"
	"school/backend/models"
)

type question struct {
	Prompt  string   `json:"prompt"`
	Options []string `json:"options,omitempty"`
	Correct *int     `json:"correct,omitempty"`
	Points  int      `json:"points"`
}

func (api API) Assessments(w http.ResponseWriter, r *http.Request) {
	claims := middleware.Current(r)
	if r.Method == http.MethodGet {
		const columns = "SELECT e.id, e.title, a.id AS allocation_id, b.name AS subject_name"
		const joins = " FROM assessments e JOIN teacher_allocations a ON a.id = e.allocation_id JOIN subjects b ON b.id = a.subject_id"
		if claims.Role == models.Teacher {
			api.list(w, r, columns+joins+" WHERE a.teacher_id = ? ORDER BY e.id DESC", claims.UserID)
		} else {
			api.list(w, r, columns+`, s.mcq_score, s.written_score`+joins+`
   LEFT JOIN assessment_submissions s ON s.assessment_id = e.id AND s.student_id = ?
   WHERE s.id IS NOT NULL OR EXISTS (SELECT 1 FROM student_profiles p
    WHERE p.user_id = ? AND p.class_id=a.class_id AND p.section_id=a.section_id)
   ORDER BY e.id DESC`, claims.UserID, claims.UserID)
		}
		return
	}
	var input struct {
		AllocationID uint64     `json:"allocation_id"`
		Title        string     `json:"title"`
		Questions    []question `json:"questions"`
	}
	if !readJSONLimit(w, r, &input, 1<<20) {
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	if input.AllocationID == 0 || !validText(input.Title, 150) || len(input.Questions) == 0 || len(input.Questions) > 30 {
		badRequest(w, "Provide a title, allocation, and 1?30 questions")
		return
	}
	for _, q := range input.Questions {
		if !validText(strings.TrimSpace(q.Prompt), 1000) || q.Points < 1 || q.Points > 100 ||
			(len(q.Options) == 0 && q.Correct != nil) ||
			(len(q.Options) != 0 && (len(q.Options) < 2 || len(q.Options) > 6 || q.Correct == nil || *q.Correct < 0 || *q.Correct >= len(q.Options))) {
			badRequest(w, "Invalid question, options, answer key, or points")
			return
		}
		for _, option := range q.Options {
			if !validText(strings.TrimSpace(option), 300) {
				badRequest(w, "Invalid answer option")
				return
			}
		}
	}
	data, err := json.Marshal(input.Questions)
	if err != nil {
		internalError(w, err)
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO assessments (allocation_id, title, questions)
 SELECT id, ?, ? FROM teacher_allocations WHERE id = ? AND teacher_id = ?`, input.Title, string(data), input.AllocationID, claims.UserID)
	if err == nil {
		count, countErr := result.RowsAffected()
		if countErr != nil {
			internalError(w, countErr)
			return
		}
		if count == 0 {
			forbidden(w)
			return
		}
	}
	mutation(w, result, err, r.Method)
}

func (api API) studentQuestions(w http.ResponseWriter, r *http.Request, id uint64) ([]question, bool) {
	var questions []question
	var raw []byte
	err := api.DB.QueryRowContext(r.Context(), "SELECT e.questions"+allocationRoster+`
 JOIN assessments e ON e.allocation_id = a.id WHERE e.id = ? AND p.user_id = ?`, id, middleware.Current(r).UserID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		forbidden(w)
		return nil, false
	}
	if err != nil {
		internalError(w, err)
		return nil, false
	}
	if err := json.Unmarshal(raw, &questions); err != nil {
		internalError(w, err)
		return nil, false
	}
	return questions, true
}

type assessmentAnswer struct {
	Choice *int   `json:"choice,omitempty"`
	Text   string `json:"text,omitempty"`
}

func (api API) TakeAssessment(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	questions, ok := api.studentQuestions(w, r, id)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		for i := range questions {
			questions[i].Correct = nil
		}
		middleware.Write(w, http.StatusOK, questions, "")
		return
	}
	var input struct {
		Answers []assessmentAnswer `json:"answers"`
	}
	if !readJSONLimit(w, r, &input, 1<<20) {
		return
	}
	if len(input.Answers) != len(questions) {
		badRequest(w, "Answer each question")
		return
	}
	score := 0
	var writtenScore any = 0
	for i, q := range questions {
		answer := input.Answers[i]
		if q.Correct == nil {
			writtenScore = nil
			if answer.Choice != nil || !validText(strings.TrimSpace(answer.Text), 4000) {
				badRequest(w, "Enter a written answer")
				return
			}
			continue
		}
		if answer.Choice == nil || *answer.Choice < 0 || *answer.Choice >= len(q.Options) || answer.Text != "" {
			badRequest(w, "Select a valid answer")
			return
		}
		if *answer.Choice == *q.Correct {
			score += q.Points
		}
	}
	raw, err := json.Marshal(input.Answers)
	if err != nil {
		internalError(w, err)
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO assessment_submissions (assessment_id, student_id, answers, mcq_score, written_score)
 SELECT e.id, p.user_id, ?, ?, ?`+allocationRoster+`
 JOIN assessments e ON e.allocation_id = a.id WHERE e.id = ? AND p.user_id = ?`, string(raw), score, writtenScore, id, middleware.Current(r).UserID)
	if err != nil {
		databaseError(w, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		internalError(w, err)
		return
	}
	if count == 0 {
		forbidden(w)
		return
	}
	middleware.Write(w, http.StatusCreated, map[string]any{"mcq_score": score, "written_score": writtenScore}, "")
}

func (api API) Submissions(w http.ResponseWriter, r *http.Request) {
	id, ok := optionalID(w, r.PathValue("id"))
	if !ok {
		return
	}
	teacher := middleware.Current(r).UserID
	const joins = ` FROM assessment_submissions s JOIN assessments e ON e.id = s.assessment_id
  JOIN teacher_allocations a ON a.id = e.allocation_id JOIN users u ON u.id = s.student_id`
	if r.Method == http.MethodGet {
		api.list(w, r, `SELECT s.id, u.full_name, s.mcq_score, s.written_score, s.answers, e.questions`+
			joins+" WHERE e.id = ? AND a.teacher_id = ? ORDER BY s.id", id, teacher)
		return
	}
	var input struct {
		Score *int `json:"written_score"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	var raw []byte
	err := api.DB.QueryRowContext(r.Context(), "SELECT e.questions"+joins+" WHERE s.id = ? AND a.teacher_id = ?", id, teacher).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		forbidden(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	var questions []question
	if err := json.Unmarshal(raw, &questions); err != nil {
		internalError(w, err)
		return
	}
	max := 0
	for _, q := range questions {
		if q.Correct == nil {
			max += q.Points
		}
	}
	if input.Score == nil || *input.Score < 0 || *input.Score > max || max == 0 {
		badRequest(w, "Written score is outside the permitted range")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `UPDATE assessment_submissions s
 JOIN assessments e ON e.id = s.assessment_id JOIN teacher_allocations a ON a.id = e.allocation_id
 SET s.written_score = ? WHERE s.id = ? AND a.teacher_id = ?`, *input.Score, id, teacher)
	mutation(w, result, err, r.Method)
}
