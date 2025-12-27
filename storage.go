package main

import "context"

type Storage interface {
	GetStudents(ctx context.Context) ([]Student, error)
	GetStudent(ctx context.Context, identificationNumber string) (Student, error)
	InsertStudent(ctx context.Context, student Student) (Student, error)
	DeleteStudentByIdentificationNumber(ctx context.Context, identificationNumber string) error
	GetLecturers(ctx context.Context) ([]Lecturer, error)
	GetCourses(ctx context.Context) ([]Course, error)
	Ping(ctx context.Context) error
	Close() error
}
