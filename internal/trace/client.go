package trace

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
)

// Mark asks the recorder at sock to end the current record, and waits until it is written.
func Mark(sock string, req Request) error {
	c, err := net.Dial("unix", sock)
	if err != nil {
		return fmt.Errorf("mark %q: %w", req.Name, err)
	}
	defer c.Close()
	var reply Reply
	if err := json.NewEncoder(c).Encode(req); err != nil {
		return fmt.Errorf("mark %q: send: %w", req.Name, err)
	}
	if err := json.NewDecoder(c).Decode(&reply); err != nil {
		return fmt.Errorf("mark %q: no answer: %w", req.Name, err)
	}
	if reply.Error != "" {
		return fmt.Errorf("mark %q: %w", req.Name, errors.New(reply.Error))
	}
	return nil
}
