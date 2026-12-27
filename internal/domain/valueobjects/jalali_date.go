package valueobjects

import (
	"fmt"
	"time"
)

// JalaliDate is stored as a Jalali calendar date, never as a Gregorian SQL date.
type JalaliDate struct {
	Year  int
	Month int
	Day   int
}

func (d JalaliDate) String() string { return fmt.Sprintf("%04d/%02d/%02d", d.Year, d.Month, d.Day) }

func JalaliFromGregorian(date time.Time) (JalaliDate, error) {
	date = date.UTC()
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	year := date.Year() - 621
	start, ok := yearStart(year)
	if !ok {
		return JalaliDate{}, fmt.Errorf("unsupported Gregorian date")
	}
	if date.Before(start) {
		year--
		start, ok = yearStart(year)
		if !ok {
			return JalaliDate{}, fmt.Errorf("unsupported Gregorian date")
		}
	}
	days := int(date.Sub(start).Hours() / 24)
	if days < 186 {
		return JalaliDate{Year: year, Month: days/31 + 1, Day: days%31 + 1}, nil
	}
	days -= 186
	return JalaliDate{Year: year, Month: days/30 + 7, Day: days%30 + 1}, nil
}

// yearStart calculates Nowruz using the Jalali calendar's astronomical break years.
func yearStart(year int) (time.Time, bool) {
	breaks := [...]int{-61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635, 2060, 2097, 2192, 2262, 2324, 2394, 2456, 3178}
	if year < 1 || year >= 3178 {
		return time.Time{}, false
	}
	gy, leapJ, previous := year+621, -14, breaks[0]
	for _, next := range breaks[1:] {
		jump := next - previous
		if year < next {
			n := year - previous
			leapJ += n/33*8 + (n%33+3)/4
			if jump%33 == 4 && jump-n == 4 {
				leapJ++
			}
			leapG := gy/4 - ((gy/100+1)*3)/4 - 150
			return time.Date(gy, time.March, 20+leapJ-leapG, 0, 0, 0, 0, time.UTC), true
		}
		leapJ += jump/33*8 + jump%33/4
		previous = next
	}
	return time.Time{}, false
}

func (d JalaliDate) Gregorian() (time.Time, error) {
	start, ok := yearStart(d.Year)
	if !ok || d.Month < 1 || d.Month > 12 || d.Day < 1 {
		return time.Time{}, fmt.Errorf("invalid Jalali birth date")
	}
	days := 31
	if d.Month > 6 {
		days = 30
	}
	if d.Month == 12 {
		next, valid := yearStart(d.Year + 1)
		if !valid {
			return time.Time{}, fmt.Errorf("unsupported Jalali year")
		}
		days = int(next.Sub(start).Hours()/24) - 336
	}
	if d.Day > days {
		return time.Time{}, fmt.Errorf("invalid Jalali birth date")
	}
	offset := (d.Month - 1) * 31
	if d.Month > 6 {
		offset = 186 + (d.Month-7)*30
	}
	return start.AddDate(0, 0, offset+d.Day-1), nil
}

// AddMonths advances by Jalali months and clamps the day at the end of the destination month.
func (d JalaliDate) AddMonths(months int) (JalaliDate, error) {
	if _, err := d.Gregorian(); err != nil {
		return JalaliDate{}, err
	}
	index := (d.Year-1)*12 + d.Month - 1 + months
	if index < 0 {
		return JalaliDate{}, fmt.Errorf("unsupported Jalali year")
	}
	result := JalaliDate{Year: index/12 + 1, Month: index%12 + 1, Day: d.Day}
	for result.Day >= 29 {
		if _, err := result.Gregorian(); err == nil {
			return result, nil
		}
		result.Day--
	}
	if _, err := result.Gregorian(); err != nil {
		return JalaliDate{}, err
	}
	return result, nil
}
