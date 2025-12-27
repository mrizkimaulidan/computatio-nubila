package main

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Handler handles HTTP requests for the student management system.
// It provides methods for rendering templates, processing form data,
// and interacting with storage and S3 services.
type Handler struct {
	storage       Storage                       // Database storage interface
	templates     map[string]*template.Template // Cached templates for each page
	logger        *slog.Logger                  // Structured logger for request and error tracking
	DatabaseError error                         // Persistent database connection error
	S3            S3Storage                     // S3 storage interface for file uploads
}

// NewHandler creates and initializes a new HTTP handler with the provided dependencies.
// If logger is nil, a default text logger will be created.
func NewHandler(storage Storage, logger *slog.Logger, s3 S3Storage) *Handler {
	if logger == nil {
		logFile, err := os.OpenFile("app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			defer logFile.Close()
			log.Fatal("failed to open log file:", err)
		}
		writer := io.MultiWriter(logFile, os.Stdout)
		logger = slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}

	h := &Handler{
		storage:   storage,
		templates: make(map[string]*template.Template),
		logger:    logger,
		S3:        s3,
	}
	h.loadTemplates()

	h.logger.Info("handler initialized successfully",
		"templates_loaded", len(h.templates),
		"storage_available", storage != nil,
	)
	return h
}

// add is a template helper function to perform addition of two integers.
func add(a, b int) int {
	return a + b
}

// loadTemplates loads and parses HTML templates from the embedded filesystem.
// Templates are cached in memory for efficient rendering.
func (h *Handler) loadTemplates() {
	start := time.Now()

	// Load templates from embedded templatesFS (bundled into the binary)
	pagesPattern := "templates/*/*.html"
	pages, err := fs.Glob(templatesFS, pagesPattern)
	if err != nil {
		h.logger.Error("failed to scan embedded templates directory",
			"error", err,
			"pattern", pagesPattern,
		)
		panic(err)
	}

	funcMap := template.FuncMap{
		"add": add,
	}

	templateCount := 0
	for _, page := range pages {
		relPath := strings.TrimPrefix(page, "templates/")
		relPath = strings.ReplaceAll(relPath, "\\", "/")

		tmpl := template.New(filepath.Base(page)).Funcs(funcMap)
		h.templates[relPath] = template.Must(tmpl.ParseFS(templatesFS, "templates/base.html", page))
		templateCount++
	}

	h.logger.Info("templates loaded from embedded filesystem",
		"count", templateCount,
		"duration_ms", time.Since(start).Milliseconds(),
		"templates", pages,
	)
}

// Home renders the home page of the application.
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	requestStartTime := time.Now()
	requestID := fmt.Sprintf("%d", requestStartTime.UnixNano())

	h.logger.Info("processing home page request",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
		"remote_addr", r.RemoteAddr,
	)

	data := map[string]any{
		"Title":         "Home",
		"DatabaseError": h.DatabaseError,
	}

	err := h.templates["home/index.html"].ExecuteTemplate(w, "base.html", data)
	if err != nil {
		h.logger.Error("failed to render home template",
			"request_id", requestID,
			"error", err,
			"template", "home/index.html",
		)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("home page rendered successfully",
		"request_id", requestID,
		"duration_ms", time.Since(requestStartTime).Milliseconds(),
	)
}

// StudentIndex renders the student listing page with all students from storage.
func (h *Handler) StudentIndex(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	requestID := fmt.Sprintf("%d", start.UnixNano())

	h.logger.Info("processing student list request",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
	)

	students, err := h.storage.GetStudents(r.Context())
	if err != nil {
		h.logger.Error("failed to retrieve students from storage",
			"request_id", requestID,
			"error", err,
		)
		http.Error(w, "Failed to load student data", http.StatusInternalServerError)
		return
	}

	data := map[string]any{
		"Title":         "Daftar Mahasiswa",
		"Students":      students,
		"DatabaseError": h.DatabaseError,
	}

	err = h.templates["students/index.html"].ExecuteTemplate(w, "base.html", data)
	if err != nil {
		h.logger.Error("failed to render student listing template",
			"request_id", requestID,
			"error", err,
			"template", "students/index.html",
		)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("student listing page rendered",
		"request_id", requestID,
		"duration_ms", time.Since(start).Milliseconds(),
		"student_count", len(students),
	)
}

// StudentCreate renders the form for creating a new student.
func (h *Handler) StudentCreate(w http.ResponseWriter, r *http.Request) {
	requestStartTime := time.Now()
	requestID := fmt.Sprintf("%d", requestStartTime.UnixNano())

	h.logger.Info("rendering student creation form",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
	)

	data := map[string]any{
		"Title":         "Add Student",
		"DatabaseError": h.DatabaseError,
	}

	err := h.templates["students/create.html"].ExecuteTemplate(w, "base.html", data)
	if err != nil {
		h.logger.Error("failed to render student creation form",
			"request_id", requestID,
			"error", err,
			"template", "students/create.html",
		)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("student creation form rendered",
		"request_id", requestID,
		"duration_ms", time.Since(requestStartTime).Milliseconds(),
	)
}

// StudentStore processes the submission of a new student form.
// It handles file uploads to S3 and database insertion.
func (h *Handler) StudentStore(w http.ResponseWriter, r *http.Request) {
	requestStartTime := time.Now()
	requestID := fmt.Sprintf("%d", requestStartTime.UnixNano())

	h.logger.Info("processing new student submission",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
		"content_type", r.Header.Get("Content-Type"),
	)

	// Parse form data first to access fields
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32 MB max memory
		h.logger.Error("failed to parse multipart form",
			"request_id", requestID,
			"error", err,
		)
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}
	defer func ()  {
		r.MultipartForm.RemoveAll()
	}()

	// Convert year group from string to integer
	yearGroupStr := r.FormValue("yearGroup")
	yearGroup, err := strconv.Atoi(yearGroupStr)
	if err != nil {
		h.logger.Error("invalid year group format",
			"request_id", requestID,
			"year_group_input", yearGroupStr,
			"error", err,
		)
		http.Error(w, "Year group must be a valid number", http.StatusBadRequest)
		return
	}

	student := Student{
		IdentificationNumber: r.FormValue("identificationNumber"),
		Name:                 r.FormValue("name"),
		MajorName:            r.FormValue("majorName"),
		YearGroup:            yearGroup,
		Address:              r.FormValue("address"),
	}

	h.logger.Debug("parsed student data from form",
		"request_id", requestID,
		"student_id", student.IdentificationNumber,
		"name", student.Name,
		"major", student.MajorName,
		"year_group", student.YearGroup,
	)

	// Handle file upload if present
	file, header, err := r.FormFile("picture")
	if err == nil {
		defer file.Close()

		if h.S3 == nil {
			h.logger.Warn("S3 not available, skipping picture upload",
				"request_id", requestID,
				"filename", header.Filename,
			)
		} else {
			// Generate a unique key for the picture
			ext := filepath.Ext(header.Filename)
			timestamp := time.Now().Unix()
			key := fmt.Sprintf("students/%d_%s%s", timestamp, student.IdentificationNumber, ext)

			h.logger.Info("processing student picture upload",
				"request_id", requestID,
				"original_filename", header.Filename,
				"file_size_bytes", header.Size,
				"s3_key", key,
			)

			loc, err := h.S3.PutObject(r.Context(), key, file)
			if err != nil {
				h.logger.Error("failed to upload picture to S3",
					"request_id", requestID,
					"s3_key", key,
					"error", err,
				)
				http.Error(w, "Failed to upload picture", http.StatusInternalServerError)
				return
			}

			student.PictureURL = loc
			h.logger.Info("student picture uploaded to S3 successfully",
				"request_id", requestID,
				"s3_key", key,
				"picture_url", loc,
			)
		}
	} else if err != http.ErrMissingFile {
		// Only log errors that aren't "missing file"
		h.logger.Warn("error reading uploaded file",
			"request_id", requestID,
			"error", err,
		)
	} else {
		h.logger.Debug("no picture uploaded with student form",
			"request_id", requestID,
		)
	}

	// Insert student into database
	_, err = h.storage.InsertStudent(r.Context(), student)
	if err != nil {
		h.logger.Error("failed to insert student into database",
			"request_id", requestID,
			"student_id", student.IdentificationNumber,
			"error", err,
		)
		http.Error(w, "Failed to save student data", http.StatusInternalServerError)
		return
	}

	h.logger.Info("student created successfully",
		"request_id", requestID,
		"student_id", student.IdentificationNumber,
		"duration_ms", time.Since(requestStartTime).Milliseconds(),
		"has_picture", student.PictureURL != "",
	)

	// Redirect to student listing page
	http.Redirect(w, r, "/students", http.StatusSeeOther)
}

// LecturerIndex renders the lecturer listing page with all lecturers from storage.
func (h *Handler) LecturerIndex(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	requestID := fmt.Sprintf("%d", start.UnixNano())

	h.logger.Info("processing lecturer list request",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
	)

	lecturers, err := h.storage.GetLecturers(r.Context())
	if err != nil {
		h.logger.Error("failed to retrieve lecturers from storage",
			"request_id", requestID,
			"error", err,
		)
		http.Error(w, "Failed to load lecturer data", http.StatusInternalServerError)
		return
	}

	data := map[string]any{
		"Title":         "Daftar Dosen",
		"Lecturers":     lecturers,
		"DatabaseError": h.DatabaseError,
	}

	err = h.templates["lecturers/index.html"].ExecuteTemplate(w, "base.html", data)
	if err != nil {
		h.logger.Error("failed to render lecturer listing template",
			"request_id", requestID,
			"error", err,
			"template", "lecturers/index.html",
		)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("lecturer listing page rendered",
		"request_id", requestID,
		"duration_ms", time.Since(start).Milliseconds(),
		"lecturer_count", len(lecturers),
	)
}

// CourseIndex renders the course listing page with all courses from storage.
func (h *Handler) CourseIndex(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	requestID := fmt.Sprintf("%d", start.UnixNano())

	h.logger.Info("processing course list request",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
	)

	courses, err := h.storage.GetCourses(r.Context())
	if err != nil {
		h.logger.Error("failed to retrieve courses from storage",
			"request_id", requestID,
			"error", err,
		)
		http.Error(w, "Failed to load course data", http.StatusInternalServerError)
		return
	}

	data := map[string]any{
		"Title":         "Daftar Mata Kuliah",
		"Courses":       courses,
		"DatabaseError": h.DatabaseError,
	}

	err = h.templates["courses/index.html"].ExecuteTemplate(w, "base.html", data)
	if err != nil {
		h.logger.Error("failed to render course listing template",
			"request_id", requestID,
			"error", err,
			"template", "courses/index.html",
		)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("course listing page rendered",
		"request_id", requestID,
		"duration_ms", time.Since(start).Milliseconds(),
		"course_count", len(courses),
	)
}

// StudentEdit renders the form for editing an existing student.
func (h *Handler) StudentEdit(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	requestID := fmt.Sprintf("%d", start.UnixNano())
	studentID := r.PathValue("identification_number")

	h.logger.Info("processing student edit request",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
		"student_id", studentID,
	)

	student, err := h.storage.GetStudent(r.Context(), studentID)
	if err != nil {
		h.logger.Error("failed to retrieve student for editing",
			"request_id", requestID,
			"student_id", studentID,
			"error", err,
		)
		http.Error(w, "Student not found", http.StatusNotFound)
		return
	}

	data := map[string]any{
		"Title":         "Edit Mahasiswa",
		"Student":       student,
		"DatabaseError": h.DatabaseError,
	}

	err = h.templates["students/edit.html"].ExecuteTemplate(w, "base.html", data)
	if err != nil {
		h.logger.Error("failed to render student edit form",
			"request_id", requestID,
			"student_id", studentID,
			"error", err,
			"template", "students/edit.html",
		)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("student edit form rendered",
		"request_id", requestID,
		"duration_ms", time.Since(start).Milliseconds(),
		"student_id", studentID,
	)
}

// HealthCheck renders the health check page to verify system status.
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	requestID := fmt.Sprintf("%d", start.UnixNano())

	h.logger.Info("processing health check request",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
	)

	data := map[string]any{
		"Title":         "Health Check",
		"DatabaseError": h.DatabaseError,
	}

	err := h.templates["health/index.html"].ExecuteTemplate(w, "base.html", data)
	if err != nil {
		h.logger.Error("failed to render health check template",
			"request_id", requestID,
			"error", err,
			"template", "health/index.html",
		)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("health check page rendered",
		"request_id", requestID,
		"duration_ms", time.Since(start).Milliseconds(),
	)
}

// DeleteStudentByIdentificationNumber handles deletion of a student record.
// It removes both the database record and associated S3 image.
func (h *Handler) DeleteStudentByIdentificationNumber(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	requestID := fmt.Sprintf("%d", start.UnixNano())
	identificationNumber := r.PathValue("identification_number")

	h.logger.Info("processing student deletion request",
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
		"student_id", identificationNumber,
	)

	// First retrieve the student to get picture URL for cleanup
	student, err := h.storage.GetStudent(r.Context(), identificationNumber)
	if err != nil {
		h.logger.Error("failed to retrieve student for deletion",
			"request_id", requestID,
			"student_id", identificationNumber,
			"error", err,
		)
		http.Error(w, "Student not found", http.StatusNotFound)
		return
	}

	// Delete the student record from database
	err = h.storage.DeleteStudentByIdentificationNumber(r.Context(), identificationNumber)
	if err != nil {
		h.logger.Error("failed to delete student from database",
			"request_id", requestID,
			"student_id", identificationNumber,
			"error", err,
		)
		http.Error(w, "Failed to delete student", http.StatusInternalServerError)
		return
	}

	h.logger.Info("student deleted from database",
		"request_id", requestID,
		"student_id", identificationNumber,
	)

	// Delete associated image from S3 if it exists
	if student.PictureURL != "" && h.S3 != nil {
		// Extract key from URL or construct it
		// Note: This assumes a specific key format; adjust based on your S3 implementation
		key := fmt.Sprintf("students/%s", filepath.Base(student.PictureURL))

		err = h.S3.DeleteObject(r.Context(), key)
		if err != nil {
			// Log error but don't fail the request since database deletion succeeded
			h.logger.Warn("failed to delete associated S3 object",
				"request_id", requestID,
				"student_id", identificationNumber,
				"s3_key", key,
				"error", err,
			)
		} else {
			h.logger.Info("associated S3 object deleted",
				"request_id", requestID,
				"student_id", identificationNumber,
				"s3_key", key,
			)
		}
	}

	h.logger.Info("student deletion completed successfully",
		"request_id", requestID,
		"duration_ms", time.Since(start).Milliseconds(),
		"student_id", identificationNumber,
		"picture_deleted", student.PictureURL != "",
	)

	// Redirect back to student listing page
	http.Redirect(w, r, "/students", http.StatusSeeOther)
}
