package search

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type redditSearchTransport struct {
	requests  []*http.Request
	failFirst bool
}

func (tr *redditSearchTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.requests = append(tr.requests, req)
	if tr.failFirst && len(tr.requests) == 1 {
		return nil, io.ErrUnexpectedEOF
	}
	const body = `{"data":{"children":[{"data":{"title":"found"}}]}}`
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestRedditSearchRequests(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })

	for _, want := range []int{1, 2} {
		tr := &redditSearchTransport{failFirst: want == 2}
		http.DefaultTransport = tr
		got, err := (&RedditBackend{}).Search("a & b", 3)
		if err != nil || len(got) != 1 || got[0].Title != "found" {
			t.Fatalf("failFirst=%t: results=%v err=%v", tr.failFirst, got, err)
		}
		if len(tr.requests) != want {
			t.Errorf("failFirst=%t: got %d requests, want %d", tr.failFirst, len(tr.requests), want)
		}
		for i, req := range tr.requests {
			q := req.URL.Query()
			if req.URL.Path != "/search.json" || q.Get("q") != "a & b" || q.Get("limit") != "3" || (q.Get("raw_json") == "1") != (i == 0) {
				t.Errorf("unexpected request %d: %s", i+1, req.URL)
			}
		}
	}
}
