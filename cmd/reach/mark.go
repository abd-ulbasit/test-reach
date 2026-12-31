package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"testreach/internal/record"
	"testreach/internal/trace"
)

// runMark ends the current record, from inside a recorded command.
func runMark(args []string) error {
	f := flag.NewFlagSet("mark", flag.ContinueOnError)
	var req trace.Request
	f.StringVar(&req.Status, "status", string(record.Pass), "pass, fail or skip")
	f.BoolVar(&req.Setup, "setup", false, "this part is set-up and counts for every test")
	f.DurationVar(&req.Wait, "wait", 0, "first wait for quiet, at most this long")
	sock := f.String("sock", os.Getenv(trace.SockEnv), "the recorder's socket")
	var err error
	if req.Name, err = oneArg(f, args); err != nil {
		return err
	}
	switch record.Status(req.Status) {
	case record.Pass, record.Fail, record.Skipped:
	default:
		return fmt.Errorf("status %q is not pass, fail or skip", req.Status)
	}
	if req.Name == "" && !req.Setup || *sock == "" {
		return errors.New("usage (under reach record): reach mark NAME [-status pass|fail|skip] [-setup] [-wait 3s]")
	}
	return trace.Mark(*sock, req)
}
