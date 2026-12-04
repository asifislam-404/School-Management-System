# School Management System

```text
frontend/
  index.html
  login.html
  student.html
  teacher.html
  admin.html
  guardian.html
  css/style.css
  js/app.js
  vendor/face-api/
  embed.go
backend/
  main.go
  routes.go
  database.go
  student.go
  teacher.go
  admin.go
  attendance.go
  dashboard.go
  forms.go
  export.go
  fonts/
  models/
  internal/handlers/
  internal/middleware/
  migrations/
  uploads/
config/config.go
.env.example
go.mod
go.sum
README.md
```

Use lowercase Go package names. Keep the server entry point, route wiring, and schema startup in backend/main.go, backend/routes.go, and backend/database.go. Keep configuration in config, HTTP API endpoints in backend/internal/handlers, shared authorization in backend/internal/middleware, and user types in backend/models. Render frontend HTML templates and forms in Go. Keep static styling in frontend/css. Use JavaScript only for live face enrollment and attendance.

Use MySQL, numbered SQL migrations, snake_case identifiers, InnoDB, and utf8mb4. Declare foreign keys for relationships and index foreign key columns. Use parameterized SQL for all input values.

API handlers return JSON in the form `{"success": true, "data": {}, "error": null}` or `{"success": false, "data": null, "error": "Message"}` with the appropriate HTTP status.

- SUPER_ADMIN can create ADMIN accounts and list users.
- ADMIN can list users.
- TEACHER and STUDENT use their respective dashboards.
- GUARDIAN uses the guardian dashboard and can read school records only for students linked by an administrator.
- All roles can access their own profile. Apply server-side authentication and role checks to protected routes.

Hash passwords with bcrypt. Accept JWTs through the Authorization Bearer header. Validate signature, signing method, issuer, and expiry. Keep secrets in environment configuration and omit password hashes from API responses.

## Upcoming modules

- Module 2 Dynamic Academic
- Module 3 AI Face Attendance
- Module 4 PDF Notes
- Module 5 Auto Grading
- Module 6 Cash Counter & 5% Fine

