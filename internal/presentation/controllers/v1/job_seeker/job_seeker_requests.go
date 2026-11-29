package jobseeker

import "zedlancer/backend/internal/domain/valueobjects"

type JalaliDateRequest struct {
	Year  int `json:"year" example:"1380" validate:"required" minimum:"1" maximum:"3176"`
	Month int `json:"month" example:"1" validate:"required" minimum:"1" maximum:"12"`
	Day   int `json:"day" example:"1" validate:"required" minimum:"1" maximum:"31"`
}

func (d JalaliDateRequest) value() valueobjects.JalaliDate {
	return valueobjects.JalaliDate{Year: d.Year, Month: d.Month, Day: d.Day}
}
