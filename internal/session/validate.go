package session

import (
	"encoding/json"
	"errors"
)

func (reg *registry) validateRecords(data []byte) error {
	if reg.Sessions == nil {
		var root map[string]json.RawMessage
		if err := json.Unmarshal(data, &root); err != nil || root["sessions"] == nil {
			return errors.New("invalid sessions registry")
		}
	}
	for _, r := range reg.Sessions {
		if r.SID == "" {
			return errors.New("invalid session record")
		}
	}
	return nil
}
