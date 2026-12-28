package search

import (
	"errors"
	"testing"
	"time"
)

type backendFunc func() ([]Result, error)

func (f backendFunc) Name() Source                         { return "test" }
func (f backendFunc) Available() bool                      { return true }
func (f backendFunc) Search(string, int) ([]Result, error) { return f() }

func TestSearchBackendsConcurrentPriority(t *testing.T) {
	started := make(chan struct{})
	first := backendFunc(func() ([]Result, error) {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Error("later backend did not start while the first was blocked")
		}
		return []Result{{URL: "https://example.org", Title: "first"}}, nil
	})
	failed := backendFunc(func() ([]Result, error) {
		return []Result{{Title: "partial"}}, errors.New("failed")
	})
	last := backendFunc(func() ([]Result, error) {
		close(started)
		return []Result{{URL: "https://example.org/", Title: "duplicate"}, {Title: "last"}}, nil
	})

	got := deduplicate(searchBackends([]Backend{first, failed, last}, "test", 2))
	if len(got) != 2 || got[0].Title != "first" || got[1].Title != "last" {
		t.Fatalf("unexpected results: %+v", got)
	}
}
