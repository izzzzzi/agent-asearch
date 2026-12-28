package session

import (
	"os"
	"testing"
)

func TestCleanClosed(t *testing.T) {
	t.Setenv("ASEARCH_STATE_DIR", t.TempDir())
	path := registryPath()
	const mixed = `{"sessions":[
		{"sid":"a","state":"ready","meta":{"keep":"value"}},
		{"sid":"b","state":"closed"},
		{"sid":"c","state":"searching"},
		{"sid":"d","state":"closed"}]}`
	if err := os.WriteFile(path, []byte(mixed), 0600); err != nil {
		t.Fatal(err)
	}
	if cleaned, total, err := CleanClosed(); err != nil || cleaned != 2 || total != 4 {
		t.Fatalf("cleaned=%d total=%d err=%v", cleaned, total, err)
	}
	reg, err := load()
	if err != nil {
		t.Fatal(err)
	}
	rows := reg.Sessions
	if len(rows) != 2 || rows[0].SID != "a" || rows[0].Meta["keep"] != "value" || rows[1].SID != "c" {
		t.Fatalf("unexpected survivors: %+v", rows)
	}
}

func TestCleanClosedLeavesUnchangedFilesAlone(t *testing.T) {
	t.Setenv("ASEARCH_STATE_DIR", t.TempDir())
	path := registryPath()
	for _, tt := range []struct {
		data    string
		total   int
		wantErr bool
	}{
		{`{"sessions":[{"sid":"a","state":"ready"}]}`, 1, false},
		{`{"sessions":[{"sid":"a","state":"closed"}`, 0, true},
		{`{"sessions":[{"sid":"a","state":"closed"},{"state":"ready"}]}`, 0, true},
		{`{"unexpected":[]}`, 0, true},
	} {
		if err := os.WriteFile(path, []byte(tt.data), 0600); err != nil {
			t.Fatal(err)
		}
		if cleaned, total, err := CleanClosed(); (err != nil) != tt.wantErr || cleaned != 0 || total != tt.total {
			t.Fatalf("cleaned=%d total=%d err=%v", cleaned, total, err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != tt.data {
			t.Fatalf("registry changed: %q, err=%v", got, err)
		}
	}
}
