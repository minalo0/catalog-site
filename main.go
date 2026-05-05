package main

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

type User struct {
	ID       int
	Username string
	Password string
}

type Material struct {
	ID          int
	Title       string
	Description string
	Category    string
	Author      string
	FileType    string
	CreatedAt   string
	UserID      int
}

type PageData struct {
	User       *User
	Materials  []Material
	Material   *Material
	Categories []string
	Error      string
	Success    string
	Search     string
	Category   string
	Page       int
	TotalPages int
	HasPrev    bool
	HasNext    bool
	PageType   string
}

var db *sql.DB
var store = sessions.NewCookieStore([]byte("secret-key-change-in-production"))
var templates *template.Template

const itemsPerPage = 12

func main() {
	var err error

	db, err = sql.Open("sqlite", "catalog.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	db.Exec("PRAGMA journal_mode=WAL;")

	initDB()

	templates = template.Must(template.New("").Funcs(template.FuncMap{
		"trim": func(s string, n int) string {
			if len(s) > n {
				return s[:n] + "..."
			}
			return s
		},
		"seq": func(n int) []int {
			seq := make([]int, n)
			for i := range seq {
				seq[i] = i + 1
			}
			return seq
		},
		"add":  func(a, b int) int { return a + b },
		"sub":  func(a, b int) int { return a - b },
		"year": func() int { return time.Now().Year() },
	}).ParseGlob("templates/*.html"))

	http.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		http.ServeFile(w, r, "style.css")
	})

	r := mux.NewRouter()

	r.HandleFunc("/", indexHandler).Methods("GET")
	r.HandleFunc("/login", loginHandler).Methods("GET", "POST")
	r.HandleFunc("/register", registerHandler).Methods("GET", "POST")
	r.HandleFunc("/logout", logoutHandler).Methods("POST")
	r.HandleFunc("/add", addHandler).Methods("GET", "POST")
	r.HandleFunc("/edit/{id}", editHandler).Methods("GET", "POST")
	r.HandleFunc("/delete/{id}", deleteHandler).Methods("POST")
	r.HandleFunc("/material/{id}", viewHandler).Methods("GET")
	r.PathPrefix("/").HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mime.AddExtensionType(".css", "text/css")
	mime.AddExtensionType(".js", "application/javascript")
	fmt.Println(" Сервер запущен: http://localhost:8081")
	log.Fatal(http.ListenAndServe(":8081", r))
}

func initDB() {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS materials (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			description TEXT NOT NULL,
			category TEXT NOT NULL,
			author TEXT NOT NULL,
			file_type TEXT NOT NULL,
			user_id INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES users(id)
		)`,
	}
	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			log.Printf("DB error: %v", err)
		}
	}

	var count int
	db.QueryRow("SELECT COUNT(*) FROM materials").Scan(&count)
	if count == 0 {
		demoMaterials := []struct {
			title, desc, cat, author, ft string
		}{
			{"Введение в алгоритмы", "Базовые алгоритмы сортировки и поиска с примерами кода на Python", "Программирование", "Иванов А.С.", "PDF"},
			{"Линейная алгебра", "Конспект лекций по линейной алгебре: матрицы, определители, векторы", "Математика", "Петрова М.В.", "PDF"},
			{"Основы физики", "Механика, термодинамика и электродинамика для начинающих", "Физика", "Сидоров К.Л.", "PDF"},
			{"История России", "Полный курс истории России с древнейших времён до наших дней", "История", "Козлова Е.Н.", "DOCX"},
			{"Английский язык B2", "Учебное пособие по английскому языку уровня Upper-Intermediate", "Языки", "Smith J.", "PDF"},
			{"Базы данных SQL", "Проектирование и оптимизация реляционных баз данных", "Программирование", "Новиков Д.А.", "PDF"},
			{"Органическая химия", "Строение и свойства органических соединений, реакции", "Химия", "Белова О.И.", "PDF"},
			{"Экономическая теория", "Микро- и макроэкономика: основы и практические задачи", "Экономика", "Фёдоров В.Г.", "PDF"},
			{"Web-разработка", "HTML, CSS, JavaScript — создание современных веб-приложений", "Программирование", "Кузнецов Р.С.", "PDF"},
			{"Биология человека", "Анатомия и физиология человека с иллюстрациями", "Биология", "Морозова Л.А.", "PDF"},
			{"Философия", "Основные философские концепции от античности до современности", "Философия", "Андреев П.П.", "DOCX"},
			{"Статистика", "Теория вероятностей и математическая статистика", "Математика", "Лебедев С.К.", "PDF"},
			{"Machine Learning", "Введение в машинное обучение: линейные модели, деревья, нейросети", "Программирование", "Чен В.", "PDF"},
			{"География мира", "Физическая и экономическая география стран мира", "География", "Орлова Т.М.", "PDF"},
			{"Право и юриспруденция", "Основы гражданского и уголовного права Российской Федерации", "Право", "Волков А.Д.", "PDF"},
		}

		hashedPw, _ := bcrypt.GenerateFromPassword([]byte("demo123"), bcrypt.DefaultCost)
		db.Exec("INSERT OR IGNORE INTO users (username, password) VALUES (?, ?)", "demo", string(hashedPw))

		var userID int
		db.QueryRow("SELECT id FROM users WHERE username = 'demo'").Scan(&userID)

		stmt, _ := db.Prepare("INSERT INTO materials (title, description, category, author, file_type, user_id) VALUES (?, ?, ?, ?, ?, ?)")
		for _, m := range demoMaterials {
			stmt.Exec(m.title, m.desc, m.cat, m.author, m.ft, userID)
		}
		stmt.Close()
	}
}

func getCurrentUser(r *http.Request) *User {
	session, _ := store.Get(r, "session")
	userID, ok := session.Values["user_id"]
	if !ok {
		return nil
	}
	u := &User{}
	err := db.QueryRow("SELECT id, username FROM users WHERE id = ?", userID).Scan(&u.ID, &u.Username)
	if err != nil {
		return nil
	}
	return u
}

func requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if getCurrentUser(r) == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	search := r.URL.Query().Get("search")
	category := r.URL.Query().Get("category")
	pageStr := r.URL.Query().Get("page")

	page := 1
	if pageStr != "" {
		if p, _ := strconv.Atoi(pageStr); p > 0 {
			page = p
		}
	}

	offset := (page - 1) * itemsPerPage

	countQuery := "SELECT COUNT(*) FROM materials WHERE 1=1"
	countArgs := []interface{}{}
	if search != "" {
		countQuery += " AND (title LIKE ? OR description LIKE ? OR author LIKE ?)"
		countArgs = append(countArgs, "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	if category != "" {
		countQuery += " AND category = ?"
		countArgs = append(countArgs, category)
	}

	var totalItems int
	db.QueryRow(countQuery, countArgs...).Scan(&totalItems)
	totalPages := (totalItems + itemsPerPage - 1) / itemsPerPage
	if totalPages == 0 {
		totalPages = 1
	}

	query := "SELECT id, title, description, category, author, file_type, created_at FROM materials WHERE 1=1"
	args := []interface{}{}
	if search != "" {
		query += " AND (title LIKE ? OR description LIKE ? OR author LIKE ?)"
		args = append(args, "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	if category != "" {
		query += " AND category = ?"
		args = append(args, category)
	}
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, itemsPerPage, offset)

	rows, err := db.Query(query, args...)
	if err != nil {
		http.Error(w, "Database error", 500)
		return
	}
	defer rows.Close()

	var materials []Material
	for rows.Next() {
		var m Material
		rows.Scan(&m.ID, &m.Title, &m.Description, &m.Category, &m.Author, &m.FileType, &m.CreatedAt)
		materials = append(materials, m)
	}

	var categories []string
	rows2, _ := db.Query("SELECT DISTINCT category FROM materials ORDER BY category")
	defer rows2.Close()
	for rows2.Next() {
		var cat string
		rows2.Scan(&cat)
		categories = append(categories, cat)
	}

	data := PageData{
		User:       getCurrentUser(r),
		Materials:  materials,
		Categories: categories,
		Search:     search,
		Category:   category,
		Page:       page,
		TotalPages: totalPages,
		HasPrev:    page > 1,
		HasNext:    page < totalPages,
		PageType:   "index",
	}

	templates.ExecuteTemplate(w, "layout.html", data)
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		templates.ExecuteTemplate(w, "layout.html", PageData{User: getCurrentUser(r), PageType: "login"})
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	var hashedPw string
	err := db.QueryRow("SELECT id, password FROM users WHERE username = ?", username).Scan(new(int), &hashedPw)
	if err != nil {
		templates.ExecuteTemplate(w, "layout.html", PageData{Error: "Неверный логин или пароль"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hashedPw), []byte(password)); err != nil {
		templates.ExecuteTemplate(w, "layout.html", PageData{Error: "Неверный логин или пароль"})
		return
	}

	var userID int
	db.QueryRow("SELECT id FROM users WHERE username = ?", username).Scan(&userID)

	session, _ := store.Get(r, "session")
	session.Values["user_id"] = userID
	session.Save(r, w)

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func registerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		templates.ExecuteTemplate(w, "layout.html", PageData{User: getCurrentUser(r), PageType: "register"})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	confirm := r.FormValue("confirm")

	if username == "" || password == "" {
		templates.ExecuteTemplate(w, "layout.html", PageData{Error: "Заполните все поля"})
		return
	}
	if len(password) < 4 {
		templates.ExecuteTemplate(w, "layout.html", PageData{Error: "Пароль минимум 4 символа"})
		return
	}
	if password != confirm {
		templates.ExecuteTemplate(w, "layout.html", PageData{Error: "Пароли не совпадают"})
		return
	}

	hashedPw, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		templates.ExecuteTemplate(w, "layout.html", PageData{Error: "Ошибка сервера"})
		return
	}

	_, err = db.Exec("INSERT INTO users (username, password) VALUES (?, ?)", username, string(hashedPw))
	if err != nil {
		templates.ExecuteTemplate(w, "layout.html", PageData{Error: "Пользователь уже существует"})
		return
	}

	templates.ExecuteTemplate(w, "layout.html", PageData{Success: "Регистрация успешна! Войдите."})
}

func logoutHandler(w http.ResponseWriter, r *http.Request) {
	session, _ := store.Get(r, "session")
	session.Values["user_id"] = nil
	session.Options.MaxAge = -1
	session.Save(r, w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func addHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	if r.Method == "GET" {
		templates.ExecuteTemplate(w, "layout.html", PageData{User: user, PageType: "add"})
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	category := strings.TrimSpace(r.FormValue("category"))
	author := strings.TrimSpace(r.FormValue("author"))
	fileType := r.FormValue("file_type")

	if title == "" || description == "" || category == "" || author == "" {
		templates.ExecuteTemplate(w, "layout.html", PageData{User: user, Error: "Заполните все поля"})
		return
	}

	_, err := db.Exec(
		"INSERT INTO materials (title, description, category, author, file_type, user_id) VALUES (?, ?, ?, ?, ?, ?)",
		title, description, category, author, fileType, user.ID,
	)
	if err != nil {
		templates.ExecuteTemplate(w, "layout.html", PageData{User: user, Error: "Ошибка при добавлении"})
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func editHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	id := mux.Vars(r)["id"]

	var m Material
	err := db.QueryRow(
		"SELECT id, title, description, category, author, file_type FROM materials WHERE id = ?", id,
	).Scan(&m.ID, &m.Title, &m.Description, &m.Category, &m.Author, &m.FileType)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if r.Method == "GET" {
		templates.ExecuteTemplate(w, "layout.html", PageData{User: user, Material: &m, PageType: "edit"})
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	category := strings.TrimSpace(r.FormValue("category"))
	author := strings.TrimSpace(r.FormValue("author"))
	fileType := r.FormValue("file_type")

	if title == "" || description == "" || category == "" || author == "" {
		templates.ExecuteTemplate(w, "layout.html", PageData{User: user, Material: &m, Error: "Заполните все поля"})
		return
	}

	_, err = db.Exec(
		"UPDATE materials SET title=?, description=?, category=?, author=?, file_type=? WHERE id=?",
		title, description, category, author, fileType, id,
	)
	if err != nil {
		templates.ExecuteTemplate(w, "layout.html", PageData{User: user, Material: &m, Error: "Ошибка при обновлении"})
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func deleteHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	id := mux.Vars(r)["id"]
	db.Exec("DELETE FROM materials WHERE id = ? AND user_id = ?", id, user.ID)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func viewHandler(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]

	var m Material
	err := db.QueryRow(
		"SELECT id, title, description, category, author, file_type, created_at FROM materials WHERE id = ?", id,
	).Scan(&m.ID, &m.Title, &m.Description, &m.Category, &m.Author, &m.FileType, &m.CreatedAt)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	templates.ExecuteTemplate(w, "layout.html", PageData{User: getCurrentUser(r), Material: &m, PageType: "view"})
}

var _ = os.DevNull
