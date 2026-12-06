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
| Teacher / office | `admin` | `admin123` |

## Pages

- `index.html` – home page: notice ticker, about the school, head teacher's message, academic info and
  grading, teachers, admission (with enquiry form), notice board, contact form, result search by roll
  number, visitor counter
- `login.html` – student and teacher login
- `student.html` – a student's own details, marksheets, GPA in each exam, change password
- `admin.html` – school office: summary, student list (add / edit / delete, enter marks, print marksheet),
  notices, admission enquiries and messages

## Roll numbers

6 digits = class (2) + section (2) + roll in section (2). `090103` is class 9, section 01, roll 03.

## Folders

```
backend/    Go server and API
database/   schema.sql and seed.sql
frontend/   html, css, js, images
```
