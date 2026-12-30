package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Event is a single calendar entry pinned to a civil date.
type Event struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	Time      string `json:"time,omitempty"`
	Title     string `json:"title"`
	Note      string `json:"note,omitempty"`
	Done      bool   `json:"done"`
	CreatedAt string `json:"created_at"`
}

// EventStore persists events as a single JSON document under /storage.
// All mutations are serialised and written atomically via temp file + rename.
type EventStore struct {
	mu   sync.Mutex
	path string
}

func NewEventStore(storageDir string) *EventStore {
	return &EventStore{path: filepath.Join(storageDir, "events.json")}
}

func (s *EventStore) loadLocked() ([]Event, error) {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []Event{}, nil
	}
	if err != nil {
		return nil, err
	}
	var evs []Event
	if err := json.Unmarshal(b, &evs); err != nil {
		return nil, err
	}
	return evs, nil
}

func (s *EventStore) saveLocked(evs []Event) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(evs, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// All returns every event sorted by date, time, then creation order.
func (s *EventStore) All() ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	evs, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(evs, func(i, j int) bool {
		if evs[i].Date != evs[j].Date {
			return evs[i].Date < evs[j].Date
		}
		if evs[i].Time != evs[j].Time {
			return evs[i].Time < evs[j].Time
		}
		return evs[i].CreatedAt < evs[j].CreatedAt
	})
	return evs, nil
}

func newEventID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return time.Now().UTC().Format("150405.000000")
	}
	return hex.EncodeToString(b)
}

// Add stores a new event and returns it with its generated ID.
func (s *EventStore) Add(ev Event) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	evs, err := s.loadLocked()
	if err != nil {
		return Event{}, err
	}
	ev.ID = newEventID()
	ev.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	evs = append(evs, ev)
	if err := s.saveLocked(evs); err != nil {
		return Event{}, err
	}
	return ev, nil
}

// Toggle flips the Done flag of one event.
func (s *EventStore) Toggle(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	evs, err := s.loadLocked()
	if err != nil {
		return err
	}
	for i := range evs {
		if evs[i].ID == id {
			evs[i].Done = !evs[i].Done
			return s.saveLocked(evs)
		}
	}
	return errors.New("event not found")
}

// Delete removes one event.
func (s *EventStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	evs, err := s.loadLocked()
	if err != nil {
		return err
	}
	out := evs[:0]
	found := false
	for _, ev := range evs {
		if ev.ID == id {
			found = true
			continue
		}
		out = append(out, ev)
	}
	if !found {
		return errors.New("event not found")
	}
	return s.saveLocked(out)
}

// Count returns the total number of stored events.
func (s *EventStore) Count() int {
	evs, err := s.All()
	if err != nil {
		return 0
	}
	return len(evs)
}
