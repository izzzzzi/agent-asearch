package session

import (
	"os"

	"github.com/izzzzzi/agent-asearch/internal/state"
)

func writeRegistry(data []byte) error {
	tmp, err := os.CreateTemp(state.StateDir(), ".sessions-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), registryPath())
}
