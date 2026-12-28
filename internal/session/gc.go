package session

import (
	"encoding/json"
	"os"
	"slices"
)

func CleanClosed() (cleaned, total int, err error) {
	if _, err := os.Stat(registryPath()); os.IsNotExist(err) {
		return 0, 0, nil
	}
	lock, err := lockRegistry()
	if err != nil {
		return 0, 0, err
	}
	defer lock.Close()

	reg, err := load()
	if err != nil {
		return 0, 0, err
	}
	total = len(reg.Sessions)
	reg.Sessions = slices.DeleteFunc(reg.Sessions, func(r Record) bool {
		return r.State == "closed"
	})
	cleaned = total - len(reg.Sessions)
	if cleaned == 0 {
		return 0, total, nil
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return 0, total, err
	}
	if err := writeRegistry(data); err != nil {
		return 0, total, err
	}
	return cleaned, total, nil
}
