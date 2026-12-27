package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Restricted reports whether this window pauses the upstream connection.
func (w Window) Restricted() bool {
	return w.Opens != "" || len(w.Days)+len(w.DateRanges)+len(w.ExcludedDates) > 0
}

// Interval returns the service date, next boundary and whether to track.
func (w Window) Interval(local time.Time) (time.Time, time.Time, bool) {
	date := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	overnight := w.Opens > w.Closes
	if overnight && local.Before(wallTime(date, w.Closes)) {
		date = date.AddDate(0, 0, -1)
	}

	opens, closes := date, date.AddDate(0, 0, 1)
	if w.Opens != "" {
		opens = wallTime(date, w.Opens)
		closes = wallTime(date, w.Closes)
		if overnight {
			closes = wallTime(date.AddDate(0, 0, 1), w.Closes)
		}
	}
	active := !local.Before(opens) && local.Before(closes) && w.operatesOn(date)
	switch {
	case local.Before(opens):
		return date, opens, active
	case !local.Before(closes):
		return date, date.AddDate(0, 0, 1), active
	default:
		return date, closes, active
	}
}

func (w Window) Departure(date time.Time, clock string) *time.Time {
	if clock == "" {
		return nil
	}
	if w.Opens > w.Closes && clock < w.Opens {
		date = date.AddDate(0, 0, 1)
	}
	departure := wallTime(date, clock)
	return &departure
}

func wallTime(date time.Time, clock string) time.Time {
	hourMinute, _ := time.Parse("15:04", clock)
	return time.Date(date.Year(), date.Month(), date.Day(), hourMinute.Hour(), hourMinute.Minute(), 0, 0, date.Location())
}

func (w Window) operatesOn(date time.Time) bool {
	if len(w.Days) != 0 && !slices.Contains(w.Days, weekday(date.Weekday())) {
		return false
	}
	day := date.Format(time.DateOnly)
	if slices.Contains(w.ExcludedDates, day) {
		return false
	}
	return len(w.DateRanges) == 0 || slices.ContainsFunc(w.DateRanges, func(r DateRange) bool {
		return day >= r.From && day <= r.Through
	})
}

func weekday(day time.Weekday) string {
	return strings.ToLower(day.String()[:3])
}

func (w Window) validate() error {
	if (w.Opens != "" || w.Closes != "") && (!validTime(w.Opens) || !validTime(w.Closes) || w.Opens == w.Closes) {
		return errors.New("service_window requires distinct opens and closes values in HH:MM")
	}
	for _, day := range w.Days {
		if !slices.Contains([]string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}, day) {
			return fmt.Errorf("invalid service_window day %q", day)
		}
	}
	for _, r := range w.DateRanges {
		if !validDate(r.From) || !validDate(r.Through) || r.From > r.Through {
			return errors.New("each date range requires a from and through date in YYYY-MM-DD order")
		}
	}
	for _, date := range w.ExcludedDates {
		if !validDate(date) {
			return fmt.Errorf("invalid excluded date %q", date)
		}
	}
	return nil
}
