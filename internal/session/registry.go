package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/izzzzzi/agent-asearch/internal/state"
)

type Record struct {
	SID       string            `json:"sid"`
	Name      string            `json:"name"`
	Query     string            `json:"query"`
	Sources   []string          `json:"sources"`
	CreatedAt time.Time         `json:"created_at"`
	TotalHits int               `json:"total_hits"`
	State     string            `json:"state"`
	Meta      map[string]string `json:"meta,omitempty"`
}

func Save(r Record) error {
	if err := state.EnsureDirs(); err != nil {
		return err
	}
	return r.store(nil)
}

func (r Record) Finish(status string, total int) error {
	previous := r
	r.State = status
	r.TotalHits = total
	return r.store(&previous)
}

// Only the two registry edits take the lock. Other commands can run during the search.
func (r Record) store(previous *Record) error {
	lock, err := lockRegistry()
	if err != nil {
		return err
	}
	defer lock.Close()
	data, err := readRegistry()
	if err != nil {
		return err
	}
	// Reuse existing records only if this is an intact snapshot we wrote.
	if head, ok := verifiedPrefix(data); ok {
		if previous == nil {
			if len(head) > len(registryStart) {
				head = append(head, ',')
			}
		} else {
			old, err := json.Marshal(previous)
			if err != nil {
				return err
			}
			head, ok = bytes.CutSuffix(head, old)
		}
		if ok {
			row, err := json.Marshal(r)
			if err != nil {
				return err
			}
			return writeSnapshot(append(head, row...))
		}
	}
	// Older registries and sessions moved by a concurrent command need a typed lookup.
	reg, err := decode(data)
	if err != nil {
		return err
	}
	if previous == nil {
		reg.Sessions = append(reg.Sessions, r)
		return reg.save()
	}
	for i, rec := range reg.Sessions {
		if rec.SID == r.SID {
			reg.Sessions[i].State = r.State
			reg.Sessions[i].TotalHits = r.TotalHits
			return reg.save()
		}
	}
	return nil
}

func Get(sid string) (Record, bool) {
	reg, err := load()
	if err != nil {
		return Record{}, false
	}
	for _, r := range reg.Sessions {
		if r.SID == sid {
			return r, true
		}
	}
	return Record{}, false
}

// List returns sessions newest first. An empty slice means no sessions, nil means a read error.
func List() []Record {
	reg, err := load()
	if err != nil {
		return nil
	}
	if reg.Sessions == nil {
		return []Record{}
	}
	sort.Slice(reg.Sessions, func(i, j int) bool {
		return reg.Sessions[i].CreatedAt.After(reg.Sessions[j].CreatedAt)
	})
	return reg.Sessions
}

func Remove(sid string) error {
	lock, err := lockRegistry()
	if err != nil {
		return err
	}
	defer lock.Close()
	reg, err := load()
	if err != nil {
		return err
	}
	filtered := reg.Sessions[:0]
	for _, r := range reg.Sessions {
		if !strings.EqualFold(r.SID, sid) {
			filtered = append(filtered, r)
		}
	}
	reg.Sessions = filtered
	return reg.save()
}

const registryStart = `{"sessions":[`

func footer(head []byte) string {
	return fmt.Sprintf(`],"_crc32":"%08x"}`, crc32.ChecksumIEEE(head))
}

func verifiedPrefix(data []byte) ([]byte, bool) {
	n := bytes.LastIndexByte(data, ']')
	if n < len(registryStart) || !bytes.HasPrefix(data, []byte(registryStart)) {
		return nil, false
	}
	return data[:n], string(data[n:]) == footer(data[:n])
}

func (reg *registry) save() error {
	if reg.Sessions == nil {
		reg.Sessions = []Record{}
	}
	data, err := json.Marshal(reg)
	if err != nil {
		return err
	}
	head, ok := bytes.CutSuffix(data, []byte(`]}`))
	if !ok {
		return errors.New("invalid sessions registry")
	}
	return writeSnapshot(head)
}

func writeSnapshot(head []byte) error {
	return writeRegistry(append(head, footer(head)...))
}

func Lock(sid string) error {
	f := filepath.Join(state.SessionsDir(), sid+".lock")
	return os.WriteFile(f, []byte("locked"), 0600)
}

func Unlock(sid string) error {
	f := filepath.Join(state.SessionsDir(), sid+".lock")
	return os.Remove(f)
}

type registry struct {
	Sessions []Record `json:"sessions"`
	Checksum string   `json:"_crc32,omitempty"`
}

func load() (*registry, error) {
	data, err := readRegistry()
	if err != nil {
		return nil, err
	}
	return decode(data)
}

func readRegistry() ([]byte, error) {
	data, err := os.ReadFile(registryPath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	return data, err
}

func decode(data []byte) (*registry, error) {
	if data == nil {
		return new(registry), nil
	}
	reg, err := parse(data)
	if err != nil {
		return nil, err
	}
	if reg.Checksum != "" {
		if _, ok := verifiedPrefix(data); !ok {
			return nil, errors.New("invalid sessions checksum")
		}
		reg.Checksum = ""
	}
	return reg, nil
}

func parse(data []byte) (*registry, error) {
	var reg registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, err
	}
	return &reg, reg.validateRecords(data)
}

func registryPath() string {
	return filepath.Join(state.StateDir(), "sessions.json")
}
