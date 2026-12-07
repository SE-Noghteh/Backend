package service

import (
	"context"
	"encoding/json"
	"math"
	"time"
	_ "time/tzdata"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/valueobjects"
)

func (s *SkillPassportService) Activity(ctx context.Context, seeker uint64, now time.Time) (*entities.PassportActivity, error) {
	tehran, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return nil, err
	}
	today := passportCalendarDay(now.In(tehran))
	current, err := valueobjects.JalaliFromGregorian(today)
	if err != nil {
		return nil, err
	}

	activity := &entities.PassportActivity{Months: make([]entities.PassportActivityMonth, 12)}
	var boundaries [13]time.Time
	year, month := current.Year-1, current.Month
	for i := range boundaries {
		month++
		if month == 13 {
			year++
			month = 1
		}
		boundaries[i], err = (valueobjects.JalaliDate{Year: year, Month: month, Day: 1}).Gregorian()
		if err != nil {
			return nil, err
		}
		if i < 12 {
			activity.Months[i] = entities.PassportActivityMonth{Year: year, Month: month}
		}
	}
	until := today.AddDate(0, 0, 1)
	agreements, err := s.repo.ActivityAgreements(ctx, seeker, now)
	if err != nil {
		return nil, err
	}
	for _, agreement := range agreements {
		var terms entities.JobPostingDetails
		if err := json.Unmarshal(agreement.Terms, &terms); err != nil {
			return nil, err
		}
		start := passportCalendarDay(agreement.StartsAt.In(tehran))
		var end time.Time
		if agreement.EndsAt != nil {
			end = passportCalendarDay(agreement.EndsAt.In(tehran))
		} else if terms.DeliveryDeadline != "" {
			end, err = time.Parse(time.DateOnly, terms.DeliveryDeadline)
			if err != nil {
				return nil, err
			}
			if end.Equal(start) {
				end = end.AddDate(0, 0, 1)
			}
		}
		if !end.After(start) {
			continue
		}
		var hoursPerDay float64
		if terms.AgreedHours != nil {
			hoursPerDay = float64(*terms.AgreedHours) / (end.Sub(start).Hours() / 24)
		} else if terms.Internship != nil {
			hoursPerDay = float64(terms.Internship.HoursPerWeek) / 7
		}
		if until.Before(end) {
			end = until
		}
		for i := range activity.Months {
			from, to := start, end
			if boundaries[i].After(from) {
				from = boundaries[i]
			}
			if boundaries[i+1].Before(to) {
				to = boundaries[i+1]
			}
			if !to.After(from) {
				continue
			}
			hours := to.Sub(from).Hours() / 24 * hoursPerDay
			switch agreement.OpportunityType {
			case entities.WorkPosting:
				activity.Months[i].WorkHours += hours
			case entities.InternshipPosting:
				activity.Months[i].InternshipHours += hours
			}
		}
	}
	for i := range activity.Months {
		month := &activity.Months[i]
		activity.WorkHours += month.WorkHours
		activity.InternshipHours += month.InternshipHours
		month.WorkHours = roundPassportHours(month.WorkHours)
		month.InternshipHours = roundPassportHours(month.InternshipHours)
	}
	activity.WorkHours = roundPassportHours(activity.WorkHours)
	activity.InternshipHours = roundPassportHours(activity.InternshipHours)
	return activity, nil
}

func passportCalendarDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func roundPassportHours(hours float64) float64 { return math.Round(hours*100) / 100 }
