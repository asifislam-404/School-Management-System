package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"school/backend/internal/middleware"
	"school/backend/models"
)

func (api API) Fees(w http.ResponseWriter, r *http.Request) {
	claims := middleware.Current(r)
	if r.Method == http.MethodGet {
		query := `SELECT i.id, i.title, u.full_name, DATE_FORMAT(i.due_date, '%Y-%m-%d') AS due_date,
  i.principal, i.principal_paid, i.fine_paid,
  CASE WHEN i.fine_assessed THEN i.fine WHEN i.due_date < ? THEN ((i.principal - i.principal_paid) * 5 + 50) DIV 100 ELSE 0 END AS fine
  FROM fee_invoices i JOIN users u ON u.id = i.student_id`
		args := []any{schoolDate()}
		if claims.Role == models.Student {
			query += " WHERE i.student_id = ?"
			args = append(args, claims.UserID)
		}
		api.list(w, r, query+" ORDER BY i.id DESC", args...)
		return
	}
	var input struct {
		StudentID uint64 `json:"student_id"`
		Title     string `json:"title"`
		DueDate   string `json:"due_date"`
		Amount    int64  `json:"amount"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	date, err := time.Parse(time.DateOnly, input.DueDate)
	if err != nil || date.Year() < 1000 || input.StudentID == 0 || !validText(input.Title, 150) || input.Amount <= 0 || input.Amount > 100000000000 {
		badRequest(w, "Provide a student, title, valid due date, and positive amount in poisha")
		return
	}
	result, err := api.DB.ExecContext(r.Context(), `INSERT INTO fee_invoices (student_id, title, due_date, principal)
 SELECT id, ?, ?, ? FROM users WHERE id = ? AND role = ?`, input.Title, input.DueDate, input.Amount, input.StudentID, models.Student)
	mutation(w, result, err, r.Method)
}

func (api API) CashReceipts(w http.ResponseWriter, r *http.Request) {
	claims := middleware.Current(r)
	if r.Method == http.MethodGet {
		query := `SELECT r.id, r.invoice_id, f.title, u.full_name, r.amount, r.created_at FROM cash_receipts r
  JOIN fee_invoices f ON f.id = r.invoice_id JOIN users u ON u.id = f.student_id`
		if claims.Role == models.Student {
			api.list(w, r, query+" WHERE f.student_id = ? ORDER BY r.id DESC", claims.UserID)
		} else {
			api.list(w, r, query+" ORDER BY r.id DESC")
		}
		return
	}
	var input struct {
		InvoiceID  uint64 `json:"invoice_id"`
		RequestKey string `json:"request_key"`
		Amount     int64  `json:"amount"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.InvoiceID == 0 || len(input.RequestKey) != 36 || input.Amount <= 0 {
		badRequest(w, "Provide an invoice, payment key, and positive cash amount")
		return
	}
	ctx := r.Context()
	tx, err := api.DB.BeginTx(ctx, nil)
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	var dueDate string
	var principal, principalPaid, fine, finePaid int64
	var assessed bool
	err = tx.QueryRowContext(ctx, `SELECT DATE_FORMAT(due_date, '%Y-%m-%d'), principal, principal_paid, fine, fine_paid, fine_assessed
 FROM fee_invoices WHERE id = ? FOR UPDATE`, input.InvoiceID).Scan(&dueDate, &principal, &principalPaid, &fine, &finePaid, &assessed)
	if errors.Is(err, sql.ErrNoRows) {
		middleware.Write(w, http.StatusNotFound, nil, "Invoice not found")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}

	var receiptID, invoiceID, cashierID uint64
	var amount int64
	err = tx.QueryRowContext(ctx, "SELECT id, invoice_id, cashier_id, amount FROM cash_receipts WHERE request_key = ?", input.RequestKey).
		Scan(&receiptID, &invoiceID, &cashierID, &amount)
	if err == nil {
		if invoiceID != input.InvoiceID || amount != input.Amount || cashierID != claims.UserID {
			middleware.Write(w, http.StatusConflict, nil, "Payment key was already used")
			return
		}
		middleware.Write(w, http.StatusOK, map[string]uint64{"id": receiptID}, "")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		internalError(w, err)
		return
	}

	outstanding := principal - principalPaid
	if !assessed && schoolDate() > dueDate {
		fine = (outstanding*5 + 50) / 100
		assessed = true
	}
	if input.Amount > outstanding+fine-finePaid {
		badRequest(w, "Payment exceeds the outstanding balance")
		return
	}
	principalPayment := min(input.Amount, outstanding)
	_, err = tx.ExecContext(ctx, "UPDATE fee_invoices SET principal_paid = ?, fine = ?, fine_paid = ?, fine_assessed = ? WHERE id = ?",
		principalPaid+principalPayment, fine, finePaid+input.Amount-principalPayment, assessed, input.InvoiceID)
	if err != nil {
		databaseError(w, err)
		return
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO cash_receipts (invoice_id, cashier_id, request_key, amount) VALUES (?, ?, ?, ?)",
		input.InvoiceID, claims.UserID, input.RequestKey, input.Amount)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, err)
		return
	}
	mutation(w, result, nil, r.Method)
}
