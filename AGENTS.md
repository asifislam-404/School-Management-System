# School Management System

```text
AGENTS.md
README.md
server/
  .env.example
  go.mod
  go.sum
  cmd/main.go
  internal/
    config/config.go
    db/db.go
    middleware/http.go
    handlers/handlers.go
    models/user.go
  migrations/
    001_init.sql
    embed.go
client/
  index.html
  admin.html
  teacher.html
  student.html
  css/styles.css
  js/
    api.js
    login.js
    dashboard.js
```

Use lowercase Go package names matching their directories. Keep route wiring in cmd, configuration in config, connections and schema startup in db, HTTP endpoints in handlers, shared HTTP and authorization behavior in middleware, and user types in models. Use vanilla JavaScript modules and static HTML and CSS.

Use MySQL, numbered SQL migrations, snake_case identifiers, InnoDB, and utf8mb4. Declare foreign keys for relationships and index foreign key columns. Use parameterized SQL for all input values.

API handlers return JSON in the form `{"success": true, "data": {}, "error": null}` or `{"success": false, "data": null, "error": "Message"}` with the appropriate HTTP status.

- SUPER_ADMIN can create ADMIN accounts and list users.
- ADMIN can list users.
- TEACHER and STUDENT use their respective dashboards.
- All four roles can access their own profile. Apply server-side authentication and role checks to protected routes.

Hash passwords with bcrypt. Accept JWTs through the Authorization Bearer header. Validate signature, signing method, issuer, and expiry. Keep secrets in environment configuration and omit password hashes from API responses.

## Upcoming modules

- Module 2 Dynamic Academic
- Module 3 AI Face Attendance
- Module 4 PDF Notes
- Module 5 Auto Grading
- Module 6 Cash Counter & 5% Fine

