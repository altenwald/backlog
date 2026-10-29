package scheduler

import (
	"context"
	"sync"
	"time"

	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/notify"
	"github.com/altenwald/backlog/pkg/store"
)

type OverdueTask struct {
	ProjectSlug string     `json:"project_slug"`
	ProjectName string     `json:"project_name"`
	Task        model.Task `json:"task"`
	DueAt       time.Time  `json:"due_at"`
}

type Options struct {
	PollInterval    time.Duration
	RenotifyTimeout time.Duration
	OnOverdueChange func(tasks []OverdueTask)
}

type Option func(*Options)

func WithPollInterval(d time.Duration) Option {
	return func(o *Options) {
		if d > 0 {
			o.PollInterval = d
		}
	}
}

func WithRenotifyTimeout(d time.Duration) Option {
	return func(o *Options) {
		if d > 0 {
			o.RenotifyTimeout = d
		}
	}
}

func WithOnOverdueChange(fn func([]OverdueTask)) Option {
	return func(o *Options) {
		o.OnOverdueChange = fn
	}
}

type Scheduler struct {
	store    store.Backend
	notifier notify.Notifier
	opts     Options
	mu       sync.RWMutex
	notified map[string]time.Time
	overdue  []OverdueTask
	wake     chan struct{}
}

func New(st store.Backend, notif notify.Notifier, optFns ...Option) *Scheduler {
	opts := Options{
		PollInterval:    15 * time.Second,
		RenotifyTimeout: 15 * time.Minute,
	}
	for _, fn := range optFns {
		fn(&opts)
	}

	if notif == nil {
		notif = notify.New()
	}

	return &Scheduler{
		store:    st,
		notifier: notif,
		opts:     opts,
		notified: make(map[string]time.Time),
		wake:     make(chan struct{}, 1),
	}
}

func (s *Scheduler) Start(ctx context.Context) {
	ticker := time.NewTicker(s.opts.PollInterval)
	defer ticker.Stop()

	eventCh, cancelWatch := s.store.Watch()
	defer cancelWatch()

	// Initial check on startup
	s.CheckDueTasks(time.Now())

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			s.CheckDueTasks(time.Now())

		case <-s.wake:
			s.CheckDueTasks(time.Now())

		case ev, ok := <-eventCh:
			if !ok {
				return
			}
			switch ev.Type {
			case store.EventTaskCompleted, store.EventTaskDeleted:
				s.clearNotified(ev.ProjectSlug, ev.TaskID)
				s.RequestCheck()
			case store.EventTaskCreated, store.EventTaskUpdated:
				s.RequestCheck()
			}
		}
	}
}

func (s *Scheduler) RequestCheck() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Scheduler) clearNotified(projectSlug, taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.notified, taskKey(projectSlug, taskID))
}

func (s *Scheduler) Snooze(projectSlug, taskID string, duration time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notified[taskKey(projectSlug, taskID)] = time.Now().Add(duration)
}

func (s *Scheduler) OverdueTasks() []OverdueTask {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]OverdueTask, len(s.overdue))
	copy(out, s.overdue)
	return out
}

func (s *Scheduler) OverdueCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.overdue)
}

func (s *Scheduler) CheckDueTasks(now time.Time) []OverdueTask {
	projects := s.store.ListProjects()

	var newOverdue []OverdueTask
	doneFilter := false

	for _, p := range projects {
		tasks, err := s.store.ListTasks(p.Slug, model.TaskFilter{
			Done:      &doneFilter,
			DueBefore: &now,
		})
		if err != nil {
			continue
		}

		for _, task := range tasks {
			if task.Done || task.Deprecated || task.DueAt == nil {
				continue
			}
			if task.DueAt.After(now) {
				continue
			}

			newOverdue = append(newOverdue, OverdueTask{
				ProjectSlug: p.Slug,
				ProjectName: p.Name,
				Task:        task,
				DueAt:       *task.DueAt,
			})

			// Human notification line: notify if not assigned to an AI
			if !notify.IsAI(task.Assignee) {
				s.maybeNotifyHuman(p.Slug, p.Name, task, now)
			}
		}
	}

	var changed bool
	var callback func([]OverdueTask)

	s.mu.Lock()
	if len(newOverdue) != len(s.overdue) {
		changed = true
	} else {
		for i := range newOverdue {
			if newOverdue[i].ProjectSlug != s.overdue[i].ProjectSlug ||
				newOverdue[i].Task.ID != s.overdue[i].Task.ID ||
				!newOverdue[i].DueAt.Equal(s.overdue[i].DueAt) {
				changed = true
				break
			}
		}
	}
	s.overdue = newOverdue
	if changed && s.opts.OnOverdueChange != nil {
		callback = s.opts.OnOverdueChange
	}
	s.mu.Unlock()

	if callback != nil {
		callback(newOverdue)
	}

	return newOverdue
}

func (s *Scheduler) maybeNotifyHuman(projectSlug, projectName string, task model.Task, now time.Time) {
	s.mu.Lock()
	key := taskKey(projectSlug, task.ID)
	last, exists := s.notified[key]
	shouldNotify := !exists || now.After(last.Add(s.opts.RenotifyTimeout))
	if shouldNotify {
		s.notified[key] = now
	}
	s.mu.Unlock()

	if shouldNotify && s.notifier != nil {
		_ = s.notifier.NotifyHuman(projectSlug, projectName, task)
	}
}

func taskKey(slug, id string) string {
	return slug + ":" + id
}
