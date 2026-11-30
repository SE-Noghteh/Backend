package domainerrors

import "errors"

var (
	ErrInvalidJobApplication       = errors.New("invalid job application")
	ErrJobApplicationsClosed       = errors.New("job posting is closed for applications")
	ErrJobApplicationAlreadyExists = errors.New("job application already exists")
	ErrJobApplicationNotFound      = errors.New("job application not found")
	ErrJobApplicationDecided       = errors.New("job application already decided")
)
