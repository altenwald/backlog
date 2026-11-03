package model

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sort"
	"time"
)

type Cadence string

const (
	CadenceDaily           Cadence = "daily"
	CadenceWeekly          Cadence = "weekly"
	CadenceMonthly         Cadence = "monthly"
	CadenceYearly          Cadence = "yearly"
	CadenceAfterCompletion Cadence = "after_completion"
)

type MonthlyMode string

const (
	MonthlyModeDayOfMonth      MonthlyMode = "day_of_month"
	MonthlyModeRelativeWeekday MonthlyMode = "relative_weekday"
)

type RecurrenceRule struct {
	Cadence      Cadence        `json:"cadence"`                 // daily, weekly, monthly, yearly, after_completion
	Interval     int            `json:"interval,omitempty"`      // Every N units (default 1)
	WeekdaysOnly bool           `json:"weekdays_only,omitempty"` // For daily: Monday-Friday only
	DaysOfWeek   []time.Weekday `json:"days_of_week,omitempty"`  // For weekly: [time.Monday, ...]
	MonthlyMode  MonthlyMode    `json:"monthly_mode,omitempty"`  // day_of_month, relative_weekday
	Until        *time.Time     `json:"until,omitempty"`         // End date boundary if set
	MaxCount     int            `json:"max_count,omitempty"`     // Maximum number of completions before series ends (0 = unlimited)
	Count        int            `json:"count,omitempty"`         // How many occurrences have been completed
}

// GenerateRecurrenceID creates a random unique identifier for a recurring series.
func GenerateRecurrenceID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("rec-%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("rec-%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Validate verifies that the recurrence parameters are consistent.
func (r RecurrenceRule) Validate() error {
	switch r.Cadence {
	case CadenceDaily, CadenceWeekly, CadenceMonthly, CadenceYearly, CadenceAfterCompletion:
	default:
		return fmt.Errorf("invalid cadence %q", r.Cadence)
	}
	if r.Interval < 0 {
		return errors.New("interval must be non-negative")
	}
	if r.MaxCount < 0 {
		return errors.New("max_count must be non-negative")
	}
	if r.Count < 0 {
		return errors.New("count must be non-negative")
	}
	for _, d := range r.DaysOfWeek {
		if d < time.Sunday || d > time.Saturday {
			return fmt.Errorf("invalid day of week: %d", d)
		}
	}
	return nil
}

// NextDue calculates the next due date/time based on the base schedule and completion time.
// Returns the next due date and true, or (zero time, false) if the recurrence is exhausted.
func (r RecurrenceRule) NextDue(base, completedAt time.Time) (time.Time, bool) {
	if r.MaxCount > 0 && r.Count+1 >= r.MaxCount {
		return time.Time{}, false
	}
	if r.Until != nil && !completedAt.Before(*r.Until) {
		return time.Time{}, false
	}

	interval := r.Interval
	if interval <= 0 {
		interval = 1
	}

	if base.IsZero() {
		base = completedAt
	}

	var next time.Time
	switch r.Cadence {
	case CadenceAfterCompletion:
		next = completedAt.AddDate(0, 0, interval)
	case CadenceDaily:
		next = nextDaily(base, completedAt, interval, r.WeekdaysOnly)
	case CadenceWeekly:
		next = nextWeekly(base, completedAt, interval, r.DaysOfWeek)
	case CadenceMonthly:
		next = nextMonthly(base, completedAt, interval, r.MonthlyMode)
	case CadenceYearly:
		next = nextYearly(base, completedAt, interval)
	default:
		return time.Time{}, false
	}

	if r.Until != nil && next.After(*r.Until) {
		return time.Time{}, false
	}
	return next, true
}

func nextDaily(base, completedAt time.Time, interval int, weekdaysOnly bool) time.Time {
	if weekdaysOnly {
		cur := base
		for {
			cur = cur.AddDate(0, 0, 1)
			if cur.Weekday() != time.Saturday && cur.Weekday() != time.Sunday {
				if !cur.Before(completedAt) {
					return cur
				}
			}
		}
	}

	cur := base.AddDate(0, 0, interval)
	for cur.Before(completedAt) {
		cur = cur.AddDate(0, 0, interval)
	}
	return cur
}

func nextWeekly(base, completedAt time.Time, interval int, days []time.Weekday) time.Time {
	if len(days) == 0 {
		days = []time.Weekday{base.Weekday()}
	}

	// Normalize and deduplicate weekdays, ordered Monday (0) to Sunday (6)
	dayOffsets := make([]int, 0, len(days))
	seen := make(map[time.Weekday]bool)
	for _, d := range days {
		if !seen[d] {
			seen[d] = true
			offset := int(d) - int(time.Monday)
			if offset < 0 {
				offset += 7
			}
			dayOffsets = append(dayOffsets, offset)
		}
	}
	sort.Ints(dayOffsets)

	monday := mondayOfWeek(base)

	// Check if any target day in the current week is strictly after base and >= completedAt
	for _, off := range dayOffsets {
		candidate := monday.AddDate(0, 0, off)
		if candidate.After(base) && !candidate.Before(completedAt) {
			return candidate
		}
	}

	// Advance week by interval until we find a target day >= completedAt
	for {
		monday = monday.AddDate(0, 0, 7*interval)
		for _, off := range dayOffsets {
			candidate := monday.AddDate(0, 0, off)
			if !candidate.Before(completedAt) {
				return candidate
			}
		}
	}
}

func mondayOfWeek(t time.Time) time.Time {
	offset := int(t.Weekday()) - int(time.Monday)
	if offset < 0 {
		offset += 7
	}
	return time.Date(t.Year(), t.Month(), t.Day()-offset, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func nextMonthly(base, completedAt time.Time, interval int, mode MonthlyMode) time.Time {
	if mode == MonthlyModeRelativeWeekday {
		return nextMonthlyRelative(base, completedAt, interval)
	}

	day := base.Day()
	cur := base
	for {
		cur = addMonthsClamped(cur, interval, day)
		if !cur.Before(completedAt) {
			return cur
		}
	}
}

func addMonthsClamped(t time.Time, months int, targetDay int) time.Time {
	targetYear := t.Year()
	targetMonth := int(t.Month()) + months
	for targetMonth > 12 {
		targetYear++
		targetMonth -= 12
	}
	for targetMonth < 1 {
		targetYear--
		targetMonth += 12
	}
	maxDays := daysInMonth(targetYear, time.Month(targetMonth))
	day := targetDay
	if day > maxDays {
		day = maxDays
	}
	return time.Date(targetYear, time.Month(targetMonth), day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func nextMonthlyRelative(base, completedAt time.Time, interval int) time.Time {
	weekday := base.Weekday()
	ordinal := (base.Day()-1)/7 + 1
	isLast := base.Day()+7 > daysInMonth(base.Year(), base.Month())

	targetYear := base.Year()
	targetMonth := int(base.Month())

	for {
		targetMonth += interval
		for targetMonth > 12 {
			targetYear++
			targetMonth -= 12
		}
		candidateDay := findRelativeWeekday(targetYear, time.Month(targetMonth), weekday, ordinal, isLast)
		candidate := time.Date(targetYear, time.Month(targetMonth), candidateDay, base.Hour(), base.Minute(), base.Second(), base.Nanosecond(), base.Location())
		if !candidate.Before(completedAt) {
			return candidate
		}
	}
}

func findRelativeWeekday(year int, month time.Month, targetWeekday time.Weekday, ordinal int, isLast bool) int {
	maxDays := daysInMonth(year, month)
	var matches []int
	for d := 1; d <= maxDays; d++ {
		t := time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
		if t.Weekday() == targetWeekday {
			matches = append(matches, d)
		}
	}
	if len(matches) == 0 {
		return 1
	}
	if isLast || ordinal > len(matches) {
		return matches[len(matches)-1]
	}
	if ordinal <= 1 {
		return matches[0]
	}
	return matches[ordinal-1]
}

func nextYearly(base, completedAt time.Time, interval int) time.Time {
	targetDay := base.Day()
	targetMonth := base.Month()
	targetYear := base.Year()

	for {
		targetYear += interval
		maxDays := daysInMonth(targetYear, targetMonth)
		day := targetDay
		if day > maxDays {
			day = maxDays
		}
		candidate := time.Date(targetYear, targetMonth, day, base.Hour(), base.Minute(), base.Second(), base.Nanosecond(), base.Location())
		if !candidate.Before(completedAt) {
			return candidate
		}
	}
}
