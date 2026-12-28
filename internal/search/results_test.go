package search

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestSavedResultSelection(t *testing.T) {
	t.Setenv("ASEARCH_STATE_DIR", t.TempDir())
	const sid = "abcdef01"
	want := SearchResult{
		Query: "test\nby example", Sources: []Source{SourceCode, SourceHN}, Total: 8,
		Results: []Result{
			{Seq: 5, Source: SourceCode, RawMeta: map[string]any{"source": "hn", "text": "\n,{}"}},
			{Seq: 6, Source: SourceHN, Snippet: strings.Repeat("ж", 35000), Related: []int{1, 3}},
			{Seq: 7, Source: SourceCode},
		},
	}
	if err := SaveResults(sid, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(resultsPath(sid))
	if err != nil {
		t.Fatal(err)
	}
	var legacy SearchResult
	if err := json.Unmarshal(data, &legacy); err != nil || !reflect.DeepEqual(legacy, want) {
		t.Fatalf("legacy reader did not recover saved data: %v", err)
	}
	_, rows, err := loadResults(sid)
	if err != nil || len(rows) != len(want.Results) {
		t.Fatalf("saved rows: %d, %v", len(rows), err)
	}
	old, err := json.MarshalIndent(want, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	for name, payload := range map[string][]byte{"current": data, "legacy": old} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(resultsPath(sid), payload, 0600); err != nil {
				t.Fatal(err)
			}
			for _, tt := range []struct {
				seq, limit int
				items      []Result
			}{
				{0, 1, want.Results[:1]}, {2, 1, want.Results[1:2]},
				{3, math.MaxInt, want.Results[2:]}, {4, 1, nil}, {1, 0, []Result{}},
			} {
				got, total, err := ReadResults(sid, tt.seq, tt.limit)
				if err != nil || total != want.Total || !reflect.DeepEqual(got, tt.items) {
					t.Errorf("seq=%d limit=%d: len=%d total=%d err=%v", tt.seq, tt.limit, len(got), total, err)
				}
			}
			if _, _, err := ReadResults(sid, 1, -1); err == nil {
				t.Error("negative limit accepted")
			}
			got, total, err := FilterResults(sid, SourceHN)
			if err != nil || total != want.Total || !reflect.DeepEqual(got, want.Results[1:2]) {
				t.Fatalf("filter: len=%d total=%d err=%v", len(got), total, err)
			}
			if got, _, err := FilterResults(sid, SourceReddit); err != nil || got != nil {
				t.Errorf("missing source: len=%d err=%v", len(got), err)
			}
		})
	}
}

func TestResultsRejectCorruptTail(t *testing.T) {
	t.Setenv("ASEARCH_STATE_DIR", t.TempDir())
	const sid = "abcdef01"
	sr := &SearchResult{Total: 2, Results: []Result{{Source: SourceHN}, {Seq: 2}}}
	if err := SaveResults(sid, sr); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(resultsPath(sid))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		data[:len(data)-1],
		append(bytes.Clone(data), '!'),
		bytes.Replace(data, []byte(`"seq":2`), []byte(`"seq":"bad"`), 1),
	} {
		if err := os.WriteFile(resultsPath(sid), bad, 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ReadResults(sid, 1, 1); err == nil {
			t.Error("page ignored corrupt tail")
		}
		if _, _, err := FilterResults(sid, SourceHN); err == nil {
			t.Error("filter ignored corrupt tail")
		}
	}
}
