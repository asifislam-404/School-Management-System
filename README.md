# School Management System

## MySQL setup

Install Go 1.25 or newer and run a local MySQL server with the MySQL CLI available on PATH. From PowerShell, open the MySQL prompt as root:

```powershell
mysql -u root -p
```

Run the following SQL. Replace the sample password here and in the DSN below with the same strong password.

```sql
CREATE DATABASE school_management CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'school_app'@'127.0.0.1' IDENTIFIED BY 'ReplaceThisDatabasePassword123';
GRANT CREATE, ALTER, INDEX, REFERENCES, SELECT, INSERT, UPDATE, DELETE ON school_management.* TO 'school_app'@'127.0.0.1';
EXIT;
```

## Run in PowerShell

```powershell
Set-Location 'C:\School Management System'
if (!(Test-Path .env)) { Copy-Item .env.example .env }
notepad .env
```

Set `MYSQL_DSN` to `school_app:ReplaceThisDatabasePassword123@tcp(127.0.0.1:3306)/school_management?parseTime=true` with your database password. Set `SUPER_ADMIN_PASSWORD` (8–72 UTF-8 bytes). `SUPER_ADMIN_ID` defaults to `SUPER-ADMIN`. To generate a random `JWT_SECRET` value, run:

```powershell
[Convert]::ToBase64String([System.Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
```

On Windows PowerShell 5.1, use this equivalent:

```powershell
$jwtBytes = New-Object byte[] 32
$jwtGenerator = [System.Security.Cryptography.RandomNumberGenerator]::Create()
$jwtGenerator.GetBytes($jwtBytes)
$jwtGenerator.Dispose()
[Convert]::ToBase64String($jwtBytes)
```

Paste the generated value into `.env`, then run:

```powershell
go mod tidy
go build ./...
go run ./backend
```

Open http://localhost:8080, choose **Admin Panel**, and sign in with `SUPER_ADMIN_ID` and `SUPER_ADMIN_PASSWORD`. Startup applies the numbered MySQL migrations and provisions the configured Super Admin. When upgrading, it assigns IDs to existing accounts that need them. Find the assigned IDs under **Accounts**, **Admissions**, and **Guardians** in the admin dashboard. Guardians sign in at `/guardian.html`.

Go renders the login page and all role dashboards using `html/template`. The Go server embeds the HTML templates, CSS, and live Face Attendance assets from `frontend/`. Run it from the project root so it can find `.env` and uploaded PDF notes under `backend/uploads/notes/`. Use localhost or HTTPS for camera access.

## API

| Method and path | Access |
| --- | --- |
| `POST /api/auth/login` | Public. Send `password` and one identifier as JSON. Use `admin_id`, `registration_number`, `teacher_registration_id`, or `guardian_id`. |
| `GET /api/auth/me` | All authenticated roles. |
| `POST /api/admin/sub-admins` | SUPER_ADMIN. Send `full_name`, `account_id`, and `password` as JSON. |
| `GET /api/admin/users?role=ADMIN` | SUPER_ADMIN and ADMIN. The role filter is optional. |

Send the login response's `data.token` as `Authorization: Bearer <token>` for protected requests. Tokens expire after one hour. The initial schema seeds only the configured super admin. Use the admin dashboard to create assistant admins.
