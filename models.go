package main

type Student struct {
	IdentificationNumber string
	Name                 string
	MajorName            string
	YearGroup            int
	Address              string
	PictureURL           string
}

type Lecturer struct {
	IdentificationNumber string
	Name                 string
	Position             string
}

type Course struct {
	Code        string
	Name        string
	CreditHours int
	Semester    int
}
