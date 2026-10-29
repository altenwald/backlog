package model_test

import (
	"testing"
	"time"

	"github.com/altenwald/backlog/pkg/model"
)

func TestRecurrenceValidation(t *testing.T) {
	valid := model.RecurrenceRule{Cadence: model.CadenceDaily, Interval: 1}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid, got: %v", err)
	}

	invalidCadence := model.RecurrenceRule{Cadence: "biweekly"}
	if err := invalidCadence.Validate(); err == nil {
		t.Fatal("expected error for invalid cadence, got nil")
	}

	invalidInterval := model.RecurrenceRule{Cadence: model.CadenceDaily, Interval: -1}
	if err := invalidInterval.Validate(); err == nil {
		t.Fatal("expected error for negative interval, got nil")
	}

	invalidDay := model.RecurrenceRule{Cadence: model.CadenceWeekly, DaysOfWeek: []time.Weekday{time.Weekday(99)}}
	if err := invalidDay.Validate(); err == nil {
		t.Fatal("expected error for invalid weekday, got nil")
	}
}

func TestRecurrenceDaily(t *testing.T) {
	base := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

	// Every 2 days
	rule := model.RecurrenceRule{
		Cadence:  model.CadenceDaily,
		Interval: 2,
	}

	// Completed on base day: next is Oct 3
	next, ok := rule.NextDue(base, base)
	if !ok || next != time.Date(2026, 10, 3, 9, 0, 0, 0, time.UTC) {
		t.Fatalf("expected 2026-10-03, got %v (ok=%v)", next, ok)
	}

	// Completed late (e.g. on Oct 6): next jumps to future (Oct 7)
	completedLate := time.Date(2026, 10, 6, 10, 0, 0, 0, time.UTC)
	next, ok = rule.NextDue(base, completedLate)
	if !ok || next != time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC) {
		t.Fatalf("expected 2026-10-07, got %v (ok=%v)", next, ok)
	}
}

func TestRecurrenceDailyWeekdaysOnly(t *testing.T) {
	// Friday Oct 2, 2026
	friday := time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC)
	rule := model.RecurrenceRule{
		Cadence:      model.CadenceDaily,
		WeekdaysOnly: true,
	}

	// Next after Friday is Monday Oct 5, 2026
	next, ok := rule.NextDue(friday, friday)
	if !ok || next != time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC) {
		t.Fatalf("expected Monday 2026-10-05, got %v (ok=%v)", next, ok)
	}
}

func TestRecurrenceWeeklyMultipleDays(t *testing.T) {
	// Monday Oct 5, 2026
	monday := time.Date(2026, 10, 5, 14, 0, 0, 0, time.UTC)
	rule := model.RecurrenceRule{
		Cadence:    model.CadenceWeekly,
		Interval:   1,
		DaysOfWeek: []time.Weekday{time.Monday, time.Thursday},
	}

	// Completed on Monday: next should be Thursday of the same week (Oct 8)
	next, ok := rule.NextDue(monday, monday)
	if !ok || next != time.Date(2026, 10, 8, 14, 0, 0, 0, time.UTC) {
		t.Fatalf("expected Thursday 2026-10-08, got %v (ok=%v)", next, ok)
	}

	// Completed on Thursday Oct 8: next should be Monday of the next week (Oct 12)
	thursday := time.Date(2026, 10, 8, 14, 0, 0, 0, time.UTC)
	next, ok = rule.NextDue(thursday, thursday)
	if !ok || next != time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC) {
		t.Fatalf("expected Monday 2026-10-12, got %v (ok=%v)", next, ok)
	}
}

func TestRecurrenceWeeklyBiweekly(t *testing.T) {
	// Monday Oct 5, 2026 - Every 2 weeks
	monday := time.Date(2026, 10, 5, 10, 0, 0, 0, time.UTC)
	rule := model.RecurrenceRule{
		Cadence:    model.CadenceWeekly,
		Interval:   2,
		DaysOfWeek: []time.Weekday{time.Monday},
	}

	next, ok := rule.NextDue(monday, monday)
	if !ok || next != time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC) {
		t.Fatalf("expected Monday 2026-10-19 (+2 weeks), got %v (ok=%v)", next, ok)
	}
}

func TestRecurrenceMonthlyDayOfMonthClamping(t *testing.T) {
	// Jan 31, 2026
	jan31 := time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)
	rule := model.RecurrenceRule{
		Cadence:     model.CadenceMonthly,
		Interval:    1,
		MonthlyMode: model.MonthlyModeDayOfMonth,
	}

	// February 2026 has 28 days -> clamped to Feb 28
	next, ok := rule.NextDue(jan31, jan31)
	if !ok || next != time.Date(2026, 2, 28, 10, 0, 0, 0, time.UTC) {
		t.Fatalf("expected 2026-02-28, got %v (ok=%v)", next, ok)
	}
}

func TestRecurrenceMonthlyRelativeWeekday(t *testing.T) {
	// 2nd Tuesday of October 2026: Oct 13, 2026
	oct13 := time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC)
	rule := model.RecurrenceRule{
		Cadence:     model.CadenceMonthly,
		Interval:    1,
		MonthlyMode: model.MonthlyModeRelativeWeekday,
	}

	// 2nd Tuesday of November 2026: Nov 10, 2026
	next, ok := rule.NextDue(oct13, oct13)
	if !ok || next != time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC) {
		t.Fatalf("expected 2026-11-10, got %v (ok=%v)", next, ok)
	}
}

func TestRecurrenceAfterCompletion(t *testing.T) {
	base := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	rule := model.RecurrenceRule{
		Cadence:  model.CadenceAfterCompletion,
		Interval: 3,
	}

	// Completed on Oct 10 (irrespective of base) -> next is Oct 13
	completed := time.Date(2026, 10, 10, 15, 30, 0, 0, time.UTC)
	next, ok := rule.NextDue(base, completed)
	if !ok || next != time.Date(2026, 10, 13, 15, 30, 0, 0, time.UTC) {
		t.Fatalf("expected 2026-10-13, got %v (ok=%v)", next, ok)
	}
}

func TestRecurrenceMaxCountAndUntil(t *testing.T) {
	base := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)

	// MaxCount reached
	ruleCount := model.RecurrenceRule{
		Cadence:  model.CadenceDaily,
		MaxCount: 3,
		Count:    2,
	}
	if _, ok := ruleCount.NextDue(base, base); ok {
		t.Fatal("expected ok=false when count+1 >= max_count")
	}

	// Until date exceeded
	until := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	ruleUntil := model.RecurrenceRule{
		Cadence: model.CadenceDaily,
		Until:   &until,
	}
	completedLate := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	if _, ok := ruleUntil.NextDue(base, completedLate); ok {
		t.Fatal("expected ok=false when completedAt >= until")
	}
}

func TestGenerateRecurrenceID(t *testing.T) {
	id1 := model.GenerateRecurrenceID()
	id2 := model.GenerateRecurrenceID()
	if id1 == "" || id2 == "" || id1 == id2 {
		t.Fatalf("expected unique non-empty IDs, got id1=%q, id2=%q", id1, id2)
	}
}
