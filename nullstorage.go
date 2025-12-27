package main

import (
	"context"
	"io"
	"log"
	"log/slog"
	"os"
	"time"
)

// NullStorage is an in-memory, no-op storage implementation used when the DB is unavailable.
type NullStorage struct {
	logger *slog.Logger
}

func NewNullStorage(logger *slog.Logger) NullStorage {
	if logger == nil {
		logFile, err := os.OpenFile("app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			log.Fatal("failed to open log file:", err)
		}
		writer := io.MultiWriter(logFile, os.Stdout)
		logger = slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		}))
	}
	return NullStorage{
		logger: logger,
	}
}

func (n NullStorage) GetStudents(ctx context.Context) ([]Student, error) {
	startTime := time.Now()
	n.logger.Info("NullStorage.GetStudents called")
	n.logger.Info("NullStorage.GetStudents completed", "duration", time.Since(startTime))
	return []Student{}, nil
}

func (n NullStorage) InsertStudent(ctx context.Context, student Student) (Student, error) {
	startTime := time.Now()
	n.logger.Info("NullStorage.InsertStudent called")
	n.logger.Info("NullStorage.InsertStudent completed", "duration", time.Since(startTime))
	return Student{}, nil
}

func (n NullStorage) GetLecturers(ctx context.Context) ([]Lecturer, error) {
	startTime := time.Now()
	n.logger.Info("NullStorage.GetLecturers called")
	n.logger.Info("NullStorage.GetLecturers completed", "duration", time.Since(startTime))
	return []Lecturer{}, nil
}

func (n NullStorage) GetCourses(ctx context.Context) ([]Course, error) {
	startTime := time.Now()
	n.logger.Info("NullStorage.GetCourses called")
	n.logger.Info("NullStorage.GetCourses completed", "duration", time.Since(startTime))
	return []Course{}, nil
}

func (n NullStorage) Close() error {
	n.logger.Info("NullStorage.Close called (no-op)")
	return nil
}

func (n NullStorage) GetStudent(ctx context.Context, identificationNumber string) (Student, error) {
	startTime := time.Now()
	n.logger.Info("NullStorage.GetStudent called", "id", identificationNumber)
	n.logger.Info("NullStorage.GetStudent completed", "duration", time.Since(startTime))
	return Student{}, nil
}

func (n NullStorage) DeleteStudentByIdentificationNumber(ctx context.Context, identificationNumber string) error {
	startTime := time.Now()
	n.logger.Info("NullStorage.DeleteStudentByIdentificationNumber called", "id", identificationNumber)
	n.logger.Info("NullStorage.DeleteStudentByIdentificationNumber completed", "duration", time.Since(startTime))
	return nil
}

func (n NullStorage) Ping(ctx context.Context) error {
	return nil
}
