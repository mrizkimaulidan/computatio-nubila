package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// MySQL implements the Storage interface using a MySQL database.
// It provides methods for CRUD operations on students, lecturers, and courses.
type MySQL struct {
	db     *sql.DB      // Database connection pool
	logger *slog.Logger // Structured logger for database operations
}

// NewMySQL establishes a new connection to a MySQL database and returns a Storage implementation.
// It configures connection pooling and validates the connection before returning.
// Parameters:
//   - host: MySQL server hostname or IP address
//   - port: MySQL server port (default is 3306)
//   - dbname: Database name to connect to
//   - user: MySQL username for authentication
//   - password: MySQL password for authentication
//
// Returns:
//   - Storage: A MySQL storage implementation or error if connection fails
func NewMySQL(host, port, dbname, user, password string, logger *slog.Logger) (Storage, error) {
	// Use the provided logger
	if logger == nil {
		logFile, err := os.OpenFile("app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			log.Fatal("failed to open log file:", err)
		}
		writer := io.MultiWriter(logFile, os.Stdout)
		logger = slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		}))
	}

	logger.Info("initializing MySQL database connection",
		"host", host,
		"port", port,
		"database", dbname,
		"user", user,
	)

	// Build connection string with parseTime parameter for proper time parsing
	connectionString := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true",
		user, password, host, port, dbname)

	logger.Debug("constructed MySQL connection string",
		"host", host,
		"database", dbname,
		"connection_string_length", len(connectionString),
	)

	// Open database connection (does not establish actual connection yet)
	connectionStart := time.Now()
	db, err := sql.Open("mysql", connectionString)
	if err != nil {
		logger.Error("failed to open database connection pool",
			"error", err,
			"duration_ms", time.Since(connectionStart).Milliseconds(),
		)
		return nil, fmt.Errorf("failed to open database connection pool: %w", err)
	}

	// Configure connection pool for optimal performance
	db.SetMaxOpenConns(25)                 // Maximum number of open connections
	db.SetMaxIdleConns(25)                 // Maximum number of idle connections
	db.SetConnMaxLifetime(5 * time.Minute) // Maximum lifetime of a connection
	db.SetConnMaxIdleTime(2 * time.Minute) // Maximum idle time for a connection

	logger.Info("database connection pool configured",
		"max_open_connections", 25,
		"max_idle_connections", 25,
		"conn_max_lifetime_minutes", 5,
		"conn_max_idle_time_minutes", 2,
	)

	// Test connection with ping to ensure database is reachable
	logger.Info("testing database connectivity with ping")
	pingStart := time.Now()

	if err := db.Ping(); err != nil {
		logger.Error("database connectivity test failed",
			"error", err,
			"duration_ms", time.Since(pingStart).Milliseconds(),
			"total_duration_ms", time.Since(connectionStart).Milliseconds(),
		)
		db.Close() // Clean up connection pool on failure
		return nil, fmt.Errorf("database ping failed: %w", err)
	}

	logger.Info("MySQL database connection established successfully",
		"ping_duration_ms", time.Since(pingStart).Milliseconds(),
		"total_connection_duration_ms", time.Since(connectionStart).Milliseconds(),
		"host", host,
		"database", dbname,
	)

	return &MySQL{db: db, logger: logger}, nil
}

// DeleteStudentByIdentificationNumber removes a student record from the database.
// It deletes the student identified by their unique identification number (NIM).
// This operation cannot be undone.
func (m *MySQL) DeleteStudentByIdentificationNumber(ctx context.Context, identificationNumber string) error {
	start := time.Now()

	m.logger.Info("deleting student record",
		"operation", "delete_student",
		"student_id", identificationNumber,
		"table", "mahasiswa",
	)

	// Execute delete query
	result, err := m.db.ExecContext(ctx,
		"DELETE FROM mahasiswa WHERE nim = ?",
		identificationNumber,
	)

	if err != nil {
		m.logger.Error("failed to delete student record",
			"operation", "delete_student",
			"student_id", identificationNumber,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return fmt.Errorf("failed to delete student with ID %s: %w", identificationNumber, err)
	}

	// Check if any rows were affected
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		m.logger.Warn("unable to determine rows affected after delete",
			"operation", "delete_student",
			"student_id", identificationNumber,
			"error", err,
		)
	} else if rowsAffected == 0 {
		m.logger.Warn("no student found with provided ID for deletion",
			"operation", "delete_student",
			"student_id", identificationNumber,
			"rows_affected", rowsAffected,
		)
		// Note: Not returning error here since DELETE with non-existent ID is valid
	}

	m.logger.Info("student record deleted successfully",
		"operation", "delete_student",
		"student_id", identificationNumber,
		"rows_affected", rowsAffected,
		"duration_ms", time.Since(start).Milliseconds(),
	)

	return nil
}

// GetStudent retrieves a single student record by their identification number.
// Returns an empty Student and nil error if no student is found.
func (m *MySQL) GetStudent(ctx context.Context, identificationNumber string) (Student, error) {
	start := time.Now()

	m.logger.Info("retrieving student record",
		"operation", "get_student",
		"student_id", identificationNumber,
		"table", "mahasiswa",
	)

	var student Student

	// Execute query with context for timeout/cancellation support
	err := m.db.QueryRowContext(ctx,
		"SELECT nim, nama, jurusan, angkatan, alamat, gambar FROM mahasiswa WHERE nim = ?",
		identificationNumber,
	).Scan(&student.IdentificationNumber, &student.Name, &student.MajorName,
		&student.YearGroup, &student.Address, &student.PictureURL)

	if err != nil {
		if err == sql.ErrNoRows {
			m.logger.Info("student not found in database",
				"operation", "get_student",
				"student_id", identificationNumber,
				"duration_ms", time.Since(start).Milliseconds(),
				"result", "not_found",
			)
			return Student{}, nil // Return empty student, no error for "not found"
		}

		m.logger.Error("failed to retrieve student from database",
			"operation", "get_student",
			"student_id", identificationNumber,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return Student{}, fmt.Errorf("failed to get student %s: %w", identificationNumber, err)
	}

	m.logger.Info("student record retrieved successfully",
		"operation", "get_student",
		"student_id", identificationNumber,
		"student_name", student.Name,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "found",
	)

	return student, nil
}

// GetStudents retrieves all student records from the database.
// Returns an empty slice if no students exist.
func (m *MySQL) GetStudents(ctx context.Context) ([]Student, error) {
	start := time.Now()

	m.logger.Info("retrieving all student records",
		"operation", "get_students",
		"table", "mahasiswa",
	)

	// Query all students
	rows, err := m.db.QueryContext(ctx,
		"SELECT nim, nama, jurusan, angkatan, alamat, gambar FROM mahasiswa ORDER BY nim")

	if err != nil {
		m.logger.Error("failed to execute students query",
			"operation", "get_students",
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return nil, fmt.Errorf("failed to query students: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			m.logger.Warn("failed to close query rows",
				"operation", "get_students",
				"error", err,
			)
		}
	}()

	var students []Student
	var rowCount int

	// Iterate through result set
	for rows.Next() {
		var student Student

		if err := rows.Scan(&student.IdentificationNumber, &student.Name, &student.MajorName,
			&student.YearGroup, &student.Address, &student.PictureURL); err != nil {
			m.logger.Error("failed to scan student row",
				"operation", "get_students",
				"row_number", rowCount+1,
				"error", err,
			)
			return nil, fmt.Errorf("failed to scan student row %d: %w", rowCount+1, err)
		}

		students = append(students, student)
		rowCount++
	}

	// Check for iteration errors
	if err := rows.Err(); err != nil {
		m.logger.Error("error iterating student rows",
			"operation", "get_students",
			"error", err,
			"rows_processed", rowCount,
		)
		return nil, fmt.Errorf("error iterating student rows: %w", err)
	}

	m.logger.Info("student records retrieved successfully",
		"operation", "get_students",
		"student_count", rowCount,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", fmt.Sprintf("found_%d_students", rowCount),
	)

	return students, nil
}

// GetLecturers retrieves all lecturer records from the database.
// Returns an empty slice if no lecturers exist.
func (m *MySQL) GetLecturers(ctx context.Context) ([]Lecturer, error) {
	start := time.Now()

	m.logger.Info("retrieving all lecturer records",
		"operation", "get_lecturers",
		"table", "dosen",
	)

	rows, err := m.db.QueryContext(ctx,
		"SELECT nip, nama_dosen, jabatan FROM dosen ORDER BY nip")

	if err != nil {
		m.logger.Error("failed to execute lecturers query",
			"operation", "get_lecturers",
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return nil, fmt.Errorf("failed to query lecturers: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			m.logger.Warn("failed to close lecturer query rows",
				"operation", "get_lecturers",
				"error", err,
			)
		}
	}()

	var lecturers []Lecturer
	var rowCount int

	for rows.Next() {
		var lecturer Lecturer

		if err := rows.Scan(&lecturer.IdentificationNumber, &lecturer.Name, &lecturer.Position); err != nil {
			m.logger.Error("failed to scan lecturer row",
				"operation", "get_lecturers",
				"row_number", rowCount+1,
				"error", err,
			)
			return nil, fmt.Errorf("failed to scan lecturer row %d: %w", rowCount+1, err)
		}

		lecturers = append(lecturers, lecturer)
		rowCount++
	}

	if err := rows.Err(); err != nil {
		m.logger.Error("error iterating lecturer rows",
			"operation", "get_lecturers",
			"error", err,
			"rows_processed", rowCount,
		)
		return nil, fmt.Errorf("error iterating lecturer rows: %w", err)
	}

	m.logger.Info("lecturer records retrieved successfully",
		"operation", "get_lecturers",
		"lecturer_count", rowCount,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", fmt.Sprintf("found_%d_lecturers", rowCount),
	)

	return lecturers, nil
}

// GetCourses retrieves all course records from the database.
// Returns an empty slice if no courses exist.
func (m *MySQL) GetCourses(ctx context.Context) ([]Course, error) {
	start := time.Now()

	m.logger.Info("retrieving all course records",
		"operation", "get_courses",
		"table", "matakuliah",
	)

	rows, err := m.db.QueryContext(ctx,
		"SELECT kode_mk, nama_mk, sks, semester FROM matakuliah ORDER BY kode_mk")

	if err != nil {
		m.logger.Error("failed to execute courses query",
			"operation", "get_courses",
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return nil, fmt.Errorf("failed to query courses: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			m.logger.Warn("failed to close course query rows",
				"operation", "get_courses",
				"error", err,
			)
		}
	}()

	var courses []Course
	var rowCount int

	for rows.Next() {
		var course Course

		if err := rows.Scan(&course.Code, &course.Name, &course.CreditHours, &course.Semester); err != nil {
			m.logger.Error("failed to scan course row",
				"operation", "get_courses",
				"row_number", rowCount+1,
				"error", err,
			)
			return nil, fmt.Errorf("failed to scan course row %d: %w", rowCount+1, err)
		}

		courses = append(courses, course)
		rowCount++
	}

	if err := rows.Err(); err != nil {
		m.logger.Error("error iterating course rows",
			"operation", "get_courses",
			"error", err,
			"rows_processed", rowCount,
		)
		return nil, fmt.Errorf("error iterating course rows: %w", err)
	}

	m.logger.Info("course records retrieved successfully",
		"operation", "get_courses",
		"course_count", rowCount,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", fmt.Sprintf("found_%d_courses", rowCount),
	)

	return courses, nil
}

// InsertStudent creates a new student record in the database.
// Returns the inserted student (with any database-generated fields populated).
func (m *MySQL) InsertStudent(ctx context.Context, student Student) (Student, error) {
	start := time.Now()

	m.logger.Info("inserting new student record",
		"operation", "insert_student",
		"student_id", student.IdentificationNumber,
		"student_name", student.Name,
		"table", "mahasiswa",
	)

	// Execute insert query
	result, err := m.db.ExecContext(ctx,
		"INSERT INTO mahasiswa (nim, nama, jurusan, angkatan, alamat, gambar) VALUES(?, ?, ?, ?, ?, ?)",
		student.IdentificationNumber, student.Name, student.MajorName,
		student.YearGroup, student.Address, student.PictureURL)

	if err != nil {
		m.logger.Error("failed to insert student record",
			"operation", "insert_student",
			"student_id", student.IdentificationNumber,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return Student{}, fmt.Errorf("failed to insert student %s: %w", student.IdentificationNumber, err)
	}

	// Verify the insertion affected exactly one row
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		m.logger.Warn("unable to determine rows affected after insert",
			"operation", "insert_student",
			"student_id", student.IdentificationNumber,
			"error", err,
		)
	} else if rowsAffected != 1 {
		m.logger.Warn("unexpected rows affected after insert",
			"operation", "insert_student",
			"student_id", student.IdentificationNumber,
			"rows_affected", rowsAffected,
			"expected_rows", 1,
		)
	}

	m.logger.Info("student record inserted successfully",
		"operation", "insert_student",
		"student_id", student.IdentificationNumber,
		"student_name", student.Name,
		"rows_affected", rowsAffected,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "created",
	)

	return student, nil
}

// Close safely shuts down the database connection pool.
// It should be called when the application is shutting down to release resources.
func (m *MySQL) Close() error {
	start := time.Now()

	m.logger.Info("closing database connection pool",
		"operation", "close_database",
		"pool_type", "MySQL",
	)

	err := m.db.Close()
	if err != nil {
		m.logger.Error("failed to close database connection pool",
			"operation", "close_database",
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return fmt.Errorf("failed to close database: %w", err)
	}

	m.logger.Info("database connection pool closed successfully",
		"operation", "close_database",
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "closed",
	)

	return nil
}

// Ping verifies the database connection is still alive and responsive.
// It performs a lightweight query to validate connectivity and returns an error if the database is unreachable.
// This is useful for health checks and connection validation.
func (m *MySQL) Ping(ctx context.Context) error {
	start := time.Now()

	m.logger.Debug("checking database connectivity with ping",
		"operation", "ping_database",
	)

	// Create a context with timeout to prevent hanging
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Use SELECT 1 as a lightweight connectivity test
	const healthQuery = "SELECT 1"

	var result int
	err := m.db.QueryRowContext(pingCtx, healthQuery).Scan(&result)
	if err != nil {
		m.logger.Error("database ping failed",
			"operation", "ping_database",
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
			"result", "unhealthy",
		)
		return fmt.Errorf("database ping failed: %w", err)
	}

	// Validate the expected result
	if result != 1 {
		m.logger.Error("unexpected ping result",
			"operation", "ping_database",
			"expected_result", 1,
			"actual_result", result,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return fmt.Errorf("unexpected ping result: got %d, expected 1", result)
	}

	m.logger.Debug("database ping successful",
		"operation", "ping_database",
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "healthy",
	)

	return nil
}
