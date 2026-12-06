package main

import (
	"database/sql"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Terasree Kali Narayan Institution — school website and student records
// Run it with:  cd backend && go run .   then open http://localhost:8080

var db *sql.DB

func main() {
	loadEnvFile("../.env")
	loadEnvFile(".env")

	db = openDatabase(getEnv("DATABASE_PATH", "data/school.db"), getEnv("DATABASE_DIR", "../database"))
	defer db.Close()
	ensureAdmin()

	mux := http.NewServeMux()

	// public
	mux.HandleFunc("GET /api/overview", overview)
	mux.HandleFunc("POST /api/visitors", visitors)
	mux.HandleFunc("GET /api/teachers", listTeachers)
	mux.HandleFunc("GET /api/notices", listNotices)
	mux.HandleFunc("POST /api/admissions", addAdmission)
	mux.HandleFunc("POST /api/messages", addMessage)
	mux.HandleFunc("GET /api/results/{roll}", publicResult)

	// login
	mux.HandleFunc("POST /api/login", login)
	mux.HandleFunc("POST /api/logout", logout)
	mux.HandleFunc("GET /api/me", me)

	// student portal (each student sees only their own details)
	mux.HandleFunc("POST /api/student/login", studentLogin)
	mux.HandleFunc("POST /api/student/logout", studentLogout)
	mux.HandleFunc("GET /api/student/me", studentMe)
	mux.HandleFunc("POST /api/student/password", changeStudentPassword)

	// student management (admin only)
	mux.HandleFunc("GET /api/dashboard", adminOnly(dashboard))
	mux.HandleFunc("GET /api/exams", adminOnly(listExams))
	mux.HandleFunc("GET /api/students", adminOnly(listStudents))
	mux.HandleFunc("POST /api/students", adminOnly(addStudent))
	mux.HandleFunc("GET /api/students/{roll}", adminOnly(getStudent))
	mux.HandleFunc("PUT /api/students/{roll}", adminOnly(updateStudent))
	mux.HandleFunc("DELETE /api/students/{roll}", adminOnly(deleteStudent))
	mux.HandleFunc("PUT /api/students/{roll}/marks", adminOnly(saveMarks))
	mux.HandleFunc("GET /api/inbox", adminOnly(inbox))
	mux.HandleFunc("POST /api/notices", adminOnly(addNotice))
	mux.HandleFunc("DELETE /api/notices/{id}", adminOnly(deleteNotice))

	// unknown API routes get a JSON 404, everything else is the website
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { sendError(w, 404, "Not found") })
	mux.Handle("/", http.FileServer(http.Dir(getEnv("FRONTEND_DIR", "../frontend"))))

	listener, port := listen(getEnv("PORT", "8080"))
	log.Println("==================================================================")
	log.Println("  Terasree Kali Narayan Institution website is running.")
	log.Println("  Open this address in your browser:  http://localhost:" + port)
	log.Println("==================================================================")
	server := &http.Server{Handler: logRequests(mux), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(server.Serve(listener))
}

// listen opens the port. If it is busy (usually an old copy of this server that is
// still running in the background), it tries the next ports so the new code still starts.
func listen(port string) (net.Listener, string) {
	first, err := strconv.Atoi(port)
	if err != nil {
		log.Fatal("PORT must be a number")
	}
	for p := first; p < first+20; p++ {
		l, err := net.Listen("tcp", ":"+strconv.Itoa(p))
		if err == nil {
			if p != first {
				log.Printf("NOTE: port %d is busy, most likely an OLD copy of this server is still running.", first)
				log.Printf("      This new copy uses port %d instead. Do not use http://localhost:%d (that is the old one).", p, first)
				log.Println("      To stop the old copy: restart the computer, or on Windows run:  taskkill /F /IM tkni.exe")
			}
			return l, strconv.Itoa(p)
		}
	}
	log.Fatalf("ports %d to %d are all busy", first, first+19)
	return nil, ""
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%v)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
