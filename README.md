# Computatio Nubila — Go Web App

A modern Go web application for managing university data (students, lecturers, courses) with MySQL backend, AWS S3 file storage, and structured logging. Features a clean Bootstrap UI, interface-based architecture, and graceful degradation when services are unavailable.

---

## Quick Start

### Requirements

- Go 1.25.3+
- MySQL server (optional - app runs in degraded mode without it)
- AWS S3 bucket (optional - for file uploads)

### Installation & Running

```bash
# Clone the repository
git clone https://github.com/mrizkimaulidan/computatio-nubila.git
cd computatio-nubila

# Install dependencies
go mod download

# Build the application
go build -o ./tmp/main ./...

# Or run directly
go run main.go
```

The server starts on `:8080`. Visit http://localhost:8080

---

## Project Structure

```
├── main.go           # Application entrypoint, dependency injection
├── server.go         # HTTP server with graceful shutdown
├── handler.go        # HTTP handlers and template rendering
├── storage.go        # Storage interface definition
├── mysql.go          # MySQL storage implementation
├── nullstorage.go    # In-memory fallback storage
├── s3.go             # AWS S3 client and S3Storage interface
├── models.go         # Data models (Student, Lecturer, Course)
├── embed.go          # Embedded templates
├── templates/        # HTML templates with Bootstrap UI
│   ├── base.html
│   ├── home/
│   ├── students/
│   ├── lecturers/
│   ├── courses/
│   └── health/
├── go.mod
├── go.sum
├── .env.example      # Environment variables template
└── README.md
```

---

## Configuration

The application uses environment variables for configuration. Copy `.env.example` to `.env` and configure:

### Database Configuration (Optional)

```bash
DB_HOST=localhost
DB_PORT=3306
DB_USERNAME=your_db_user
DB_PASSWORD=your_db_password
DB_DATABASE=your_database_name
```

### AWS S3 Configuration (Optional)

```bash
# AWS credentials are loaded automatically via:
# 1. Environment variables (AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY)
# 2. AWS credentials file (~/.aws/credentials)
# 3. IAM roles (EC2/ECS/EKS)
S3_BUCKET=your-s3-bucket-name
```

If database or S3 are unavailable, the app runs in degraded mode with appropriate error messages.

---

## Features

### Core Functionality

- **Student Management**: CRUD operations with file upload support
- **Lecturer & Course Catalogs**: Read-only data display
- **Health Monitoring**: System status and database connectivity checks
- **Responsive UI**: Bootstrap 5 dark theme with mobile support

### Technical Features

- **Interface-Based Architecture**: Pluggable storage and file storage implementations
- **Structured Logging**: JSON logs to both file (`app.log`) and terminal
- **Embedded Templates**: Templates compiled into binary for easy deployment
- **Graceful Degradation**: Continues operating when services are unavailable
- **File Uploads**: Student photos stored in AWS S3 with automatic cleanup

---

## API Endpoints

| Method | Path                  | Description                                     |
| ------ | --------------------- | ----------------------------------------------- |
| GET    | `/`                   | Home page                                       |
| GET    | `/students`           | List all students                               |
| GET    | `/students/create`    | Create student form                             |
| POST   | `/students`           | Create new student (with optional photo upload) |
| GET    | `/students/{id}/edit` | Edit student form                               |
| POST   | `/students/{id}`      | Delete student (with photo cleanup)             |
| GET    | `/lecturers`          | List all lecturers                              |
| GET    | `/courses`            | List all courses                                |
| GET    | `/health`             | Health check page                               |

---

## Architecture

### Interface Design

The application uses interfaces for testability and flexibility:

- **`Storage`**: Database operations (MySQL, in-memory implementations)
- **`S3Storage`**: File storage operations (AWS S3, local implementations)

### Dependency Injection

All components receive their dependencies through constructors, enabling:

- Easy testing with mocks
- Runtime configuration changes
- Alternative implementations

### Logging

- Uses Go's `slog` package for structured logging
- Logs to both terminal and `app.log` file
- Includes request IDs, durations, and contextual information
- JSON format for production log aggregation

---

## Development

### Building

```bash
go build -o bin/app .
```

### Running Tests

```bash
go test ./...
```

### Code Quality

```bash
# Format code
go fmt ./...

# Vet for issues
go vet ./...

# Run with race detection
go run -race main.go
```

---

## Database Schema

The application expects these MySQL tables:

```sql
-- Students table
CREATE TABLE students (
    identification_number VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    major_name VARCHAR(255),
    year_group INT,
    address TEXT,
    picture_url VARCHAR(500)
);

-- Lecturers table
CREATE TABLE lecturers (
    identification_number VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    position VARCHAR(255)
);

-- Courses table
CREATE TABLE courses (
    code VARCHAR(20) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    credit_hours INT,
    semester INT
);
```

---

## Deployment

### Docker (Example)

```dockerfile
FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o main .

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /app/main .
COPY --from=builder /app/.env* ./
CMD ["./main"]
```

### Environment Variables for Production

```bash
DB_HOST=your-db-host
DB_PORT=3306
DB_USERNAME=prod-user
DB_PASSWORD=secure-password
DB_DATABASE=prod-db

S3_BUCKET=your-prod-bucket
AWS_REGION=us-east-1
```

---

## Troubleshooting

### Database Connection Issues

- Check environment variables are set correctly
- Verify MySQL server is running and accessible
- App will show database error banner and use in-memory storage

### S3 Upload Issues

- Verify AWS credentials are configured
- Check S3_BUCKET environment variable
- File uploads will be skipped gracefully

### Template Issues

- Templates are embedded in the binary
- Check `embed.go` for correct embed patterns
- Verify template files exist in `templates/` directory

### Logging Issues

- Logs appear in both terminal and `app.log`
- Check file permissions for log file creation
- JSON format includes all structured data

---

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes with tests
4. Ensure code passes `go fmt`, `go vet`, and tests
5. Submit a pull request

---

## License

This project is open source. See LICENSE file for details.
