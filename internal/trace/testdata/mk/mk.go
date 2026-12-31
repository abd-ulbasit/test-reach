// Package mk lets a test program end a record itself, without starting another process.
package mk

import (
	"encoding/json"
	"net"
	"os"
)

// Mark ends the current record.
func Mark(name string, setup bool) {
	c, err := net.Dial("unix", os.Getenv("REACH_SOCK"))
	if err != nil {
		panic(err)
	}
	defer c.Close()
	var reply struct{ Error string }
	err = json.NewEncoder(c).Encode(map[string]any{"Name": name, "Status": "pass", "Setup": setup})
	if err == nil {
		err = json.NewDecoder(c).Decode(&reply)
	}
	if err != nil || reply.Error != "" {
		panic("mark: " + reply.Error)
	}
}
