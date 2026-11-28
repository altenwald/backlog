//go:build darwin || linux || windows

package ui

import (
	"github.com/altenwald/backlog/pkg/model"
	"math"
	"time"
)

type BurnUpPoint struct {
	Date      time.Time
	DateLabel string
	Total     int
	Completed int
}

func CalculateBurnUpPoints(tasks []model.Task) []BurnUpPoint {
	if len(tasks) == 0 {
		now := time.Now()
		return []BurnUpPoint{
			{Date: now, DateLabel: now.Format("02 Jan"), Total: 0, Completed: 0},
		}
	}

	earliest := time.Now()
	for _, t := range tasks {
		if !t.InsertedAt.IsZero() && t.InsertedAt.Before(earliest) {
			earliest = t.InsertedAt
		}
	}

	now := time.Now()
	startDate := time.Date(earliest.Year(), earliest.Month(), earliest.Day(), 0, 0, 0, 0, earliest.Location())
	endDate := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())

	daysDiff := int(endDate.Sub(startDate).Hours()/24) + 1
	if daysDiff < 1 {
		daysDiff = 1
	}

	step := 1
	if daysDiff > 14 {
		step = int(math.Ceil(float64(daysDiff) / 12.0))
	}

	var points []BurnUpPoint
	curr := startDate
	for !curr.After(endDate) {
		dayEnd := time.Date(curr.Year(), curr.Month(), curr.Day(), 23, 59, 59, 999999999, curr.Location())

		tot := 0
		done := 0
		for _, t := range tasks {
			if !t.InsertedAt.IsZero() && !t.InsertedAt.After(dayEnd) {
				tot++
			}
			if t.Done && t.TerminatedAt != nil && !t.TerminatedAt.After(dayEnd) {
				done++
			}
		}

		label := curr.Format("02 Jan")
		points = append(points, BurnUpPoint{
			Date:      curr,
			DateLabel: label,
			Total:     tot,
			Completed: done,
		})

		curr = curr.AddDate(0, 0, step)
	}

	// Always ensure current moment is represented at the end
	lastPoint := points[len(points)-1]
	currentTotal := len(tasks)
	currentDone := 0
	for _, t := range tasks {
		if t.Done {
			currentDone++
		}
	}
	if lastPoint.Total != currentTotal || lastPoint.Completed != currentDone {
		points = append(points, BurnUpPoint{
			Date:      now,
			DateLabel: now.Format("02 Jan"),
			Total:     currentTotal,
			Completed: currentDone,
		})
	}

	return points
}
