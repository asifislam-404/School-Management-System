# তেরশ্রী কালী নারায়ণ ইনস্টিটিউশন — Terasree Kali Narayan Institution

School website and student records for Terasree Kali Narayan Institution, Manikganj, Dhaka.
Made for our Web Technology course.

- **Frontend:** plain HTML, CSS and JavaScript
- **Backend:** Go (`net/http`)
- **Database:** SQLite (one file, created when the server first starts)

> This is a class project, not the school's official site. All students, marks, phone
> numbers and emails are sample data.

## Running it

Install Go 1.24 or newer, then:

```bash
cd backend
go run .
```

Open http://localhost:8080

The first run creates `backend/data/school.db` and fills it with the sample data in
`database/seed.sql`. Delete the `backend/data` folder to start fresh.

Docker also works: `docker compose up --build`

Open the site through the Go server. Opening `index.html` directly shows the pages but no data.

## Logins

| Who | Username | Password |
|---|---|---|
| Student | roll number, e.g. `090201` | same as the roll number (can be changed after login) |
| Teacher | Teacher ID (e.g. `TCH-0001`) or email | `teacher123` (for seeded teachers) or password set by Admin |
| Office / Admin | `admin` | `admin123` |

## Pages

- `index.html` – home page: notice ticker, about the school, head teacher's message, academic info and
  grading, teachers, admission (with enquiry form), notice board, contact form, result search by roll
  number, visitor counter
- `login.html` – student, teacher and office/admin login
- `student.html` – student dashboard, optional **Register My Face** (with consent & underage guardian consent),
  **Give Attendance** (face scan or manual teacher alternative), attendance history, results, profile, change password
- `teacher.html` – teacher dashboard, assigned classes/sections/subjects, **Face Attendance** live session controls
  (Start/Pause/Resume/Stop + live updates + manual verification), manual attendance, attendance reports, marks entry
- `admin.html` – school office: summary, student admission with automatic `CCSSRR` roll generation & roll management,
  teacher/class/section/subject management, **Face Recognition** management (sessions, consent status, retention,
  deletion requests, corrections & audit logs), attendance reports (class-wise, section-wise, student-wise),
  examination marks, academic sessions, notices and inbox

## Roll numbers

6 digits = class (2) + section code (2) + roll in section (2). `090103` is class 9, section 01, roll 03.
New admissions preview the next roll via `GET /api/admin/students/next-roll` and recalculate/assign it inside a serialized SQLite transaction on `POST /api/students`.

## Environment Variables & Face Recognition Models

Copy `.env.example` to `.env` if you want to customize settings:

- `PORT` (default `8080`)
- `DATABASE_PATH` (default `data/school.db`)
- `ADMIN_USERNAME` / `ADMIN_PASSWORD`
- `APP_ENV` (`development` or `production`)
- `BIOMETRIC_ENCRYPTION_KEY` (64-char hex or base64 32-byte AES-256-GCM key; required in `production`, auto-generated in `backend/data/.biometric.key` for local development)
- `BIOMETRIC_RETENTION_DAYS` (default `365`)
- `BIOMETRIC_MATCH_THRESHOLD` (default `0.55`)
- `BIOMETRIC_SESSION_TTL_MINUTES` (default `60`)

Browser face detection and 128-D embeddings use `@vladmandic/face-api` (`1.7.14`) loaded from `/vendor/face-api` when present locally or from jsDelivr CDN otherwise. To vendor the models locally for offline/LAN use:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/download-face-models.ps1
```

## Folders

```
backend/    Go server and API
database/   schema.sql and seed.sql
frontend/   html, css, js, images
```
