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
GRANT CREATE, SELECT, INSERT, UPDATE ON school_management.* TO 'school_app'@'127.0.0.1';
EXIT;
```

## Run in PowerShell

```powershell
Set-Location 'C:\School Management System\server'
Copy-Item .env.example .env
notepad .env
```

Set `MYSQL_DSN` to `school_app:ReplaceThisDatabasePassword123@tcp(127.0.0.1:3306)/school_management?parseTime=true` with your database password. Set `SUPER_ADMIN_EMAIL` and `SUPER_ADMIN_PASSWORD` (8–72 UTF-8 bytes). To generate a random `JWT_SECRET` value, run:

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
go run ./cmd
```

Open http://localhost:8080 and sign in with the configured super admin. Startup creates the users table and upserts the configured account by email. The Go server serves the frontend from `../client`. For a separately hosted local client on port 5500, keep `CLIENT_ORIGIN=http://localhost:5500` in `.env`. If you change the backend port, update the URL in `client/js/api.js` for the separately hosted client.

## API

| Method and path | Access |
| --- | --- |
| `POST /api/auth/login` | Public. Send `email` and `password` as JSON. |
| `GET /api/auth/me` | All authenticated roles. |
| `POST /api/admin/sub-admins` | SUPER_ADMIN. Send `full_name`, `email`, and `password` as JSON. |
| `GET /api/admin/users?role=ADMIN` | SUPER_ADMIN and ADMIN. The role filter is optional. |

Send the login response's `data.token` as `Authorization: Bearer <token>` for protected requests. Tokens expire after one hour. The initial schema seeds only the configured super admin. Use the admin dashboard to create assistant admins.

