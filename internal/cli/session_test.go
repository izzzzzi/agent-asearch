package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/izzzzzi/agent-asearch/internal/response"
)

func TestSessionListHistory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ASEARCH_STATE_DIR", dir)
	for _, tc := range []struct {
		history string
		wantErr bool
	}{
		{"", false}, // missing file
		{`{"sessions":null}`, false},
		{`{"sessions":[],"_crc32":"wrong"}`, true},
		{`{"sessions":[]}`, false}, // repaired
	} {
		if tc.history != "" {
			if err := os.WriteFile(filepath.Join(dir, "sessions.json"), []byte(tc.history), 0600); err != nil {
				t.Fatal(err)
			}
		}
		var out, stderr bytes.Buffer
		cmd := NewRootCommand()
		cmd.SetArgs([]string{"session", "list"})
		cmd.SetOut(&out)
		cmd.SetErr(&stderr)
		err := cmd.Execute()
		if tc.wantErr {
			var detail response.Error
			if err == nil || out.Len() != 0 || json.Unmarshal(stderr.Bytes(), &detail) != nil ||
				detail.Code != "session_error" || !strings.Contains(detail.Hint, "sessions.json") {
				t.Fatalf("expected session_error, got %v, stdout %q, stderr %q", err, out.String(), stderr.String())
			}
		} else if err != nil || stderr.Len() != 0 || out.String() != "{\"count\":0,\"ok\":true,\"sessions\":[]}\n" {
			t.Fatalf("history %q: %v, stdout %q, stderr %q", tc.history, err, out.String(), stderr.String())
		}
	}
}
