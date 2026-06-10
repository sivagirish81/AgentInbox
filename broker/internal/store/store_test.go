package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/example/teleclaw/broker/internal/models"
)

func TestJSONStoreConcurrentAtomicPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "jobs.json")
	store, err := NewJSONStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := store.Put(models.Job{ID: newTestID(i), Status: models.JobQueued}); err != nil {
				t.Errorf("Put: %v", err)
			}
		}(i)
	}
	wg.Wait()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var jobs []models.Job
	if err := json.Unmarshal(data, &jobs); err != nil {
		t.Fatalf("persisted JSON is malformed: %v", err)
	}
	if len(jobs) != 25 {
		t.Fatalf("expected 25 jobs, got %d", len(jobs))
	}
	if matches, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".jobs-*.tmp")); len(matches) != 0 {
		t.Fatalf("temporary files remain: %v", matches)
	}
}

func TestJSONStoreRejectsCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewJSONStore(path); err == nil {
		t.Fatal("expected malformed store error")
	}
}

func newTestID(i int) string {
	return string(rune('a'+i/10)) + string(rune('0'+i%10))
}
