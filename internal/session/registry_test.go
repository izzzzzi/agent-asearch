package session

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestFinishPreservesHistory(t *testing.T) {
	t.Setenv("ASEARCH_STATE_DIR", t.TempDir())
	old := []byte(`{"sessions": [{"sid":"old","meta":{"keep":"value"}}]}`)
	if err := os.WriteFile(registryPath(), old, 0600); err != nil {
		t.Fatal(err)
	}
	first := Record{SID: "first", State: "searching", Query: "\\\n}\"💡"}
	second := Record{SID: "second", State: "searching"}
	for _, r := range []Record{first, second} {
		if err := Save(r); err != nil {
			t.Fatal(err)
		}
		if got, ok := Get(r.SID); !ok || got.State != "searching" {
			t.Fatalf("missing in-flight session: %+v", got)
		}
	}
	if err := second.Finish("ready", 42); err != nil {
		t.Fatal(err)
	}
	if err := first.Finish("error", 0); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := verifiedPrefix(data); !ok {
		t.Fatal("missing or invalid checksum")
	}
	var legacy struct {
		Sessions []Record `json:"sessions"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		t.Fatal(err)
	}
	rows := legacy.Sessions
	if len(rows) != 3 || rows[0].Meta["keep"] != "value" || rows[1].State != "error" || rows[1].Query != first.Query || rows[2].State != "ready" || rows[2].TotalHits != 42 {
		t.Fatalf("unexpected sessions: %+v", rows)
	}
	if err := Remove("SECOND"); err != nil {
		t.Fatal(err)
	}
	if err := second.Finish("ready", 1); err != nil {
		t.Fatal(err)
	}
	if len(List()) != 2 {
		t.Fatal("closed session was restored")
	}
}

func TestSaveRejectsCorruptHistory(t *testing.T) {
	t.Setenv("ASEARCH_STATE_DIR", t.TempDir())
	r := Record{SID: "new", State: "searching"}
	if err := Save(r); err != nil {
		t.Fatal(err)
	}
	good, err := os.ReadFile(registryPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		{}, []byte(`{"other":[]}`), []byte(`{"sessions":[{}]}`), []byte(`{"sessions":"bad"}`),
		good[:len(good)-1], bytes.Replace(good, []byte("searching"), []byte("corrupt"), 1),
	} {
		if err := os.WriteFile(registryPath(), bad, 0600); err != nil {
			t.Fatal(err)
		}
		if Save(r) == nil || r.Finish("ready", 1) == nil || Remove(r.SID) == nil {
			t.Fatalf("accepted corrupted data: %s", bad)
		}
		if got, err := os.ReadFile(registryPath()); err != nil || !bytes.Equal(got, bad) {
			t.Fatalf("overwrote %q: %v", bad, err)
		}
	}
}
