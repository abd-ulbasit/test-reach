// restarts starts a server, talks to it and kills it, fifty times, and reports how big the
// recorder, its parent, is after ten and after fifty rounds.
package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"

	"td/mk"
)

func recorder() (kb string, files int) {
	dir := fmt.Sprintf("/proc/%d", os.Getppid())
	b, err := os.ReadFile(dir + "/status")
	if err != nil {
		panic(err)
	}
	_, rest, _ := strings.Cut(string(b), "VmRSS:")
	fds, err := os.ReadDir(dir + "/fd")
	if err != nil {
		panic(err)
	}
	return strings.Fields(rest)[0], len(fds)
}

func main() {
	out := "recorder"
	for i := range 50 {
		c := exec.Command(os.Args[1])
		p, err := c.StdoutPipe()
		if err != nil {
			panic(err)
		}
		if err := c.Start(); err != nil {
			panic(err)
		}
		if _, err := bufio.NewReader(p).ReadString('\n'); err != nil {
			panic(err)
		}
		n, err := net.Dial("tcp", "127.0.0.1:18765")
		if err != nil {
			panic(err)
		}
		// The server closes the connection. Before that it may not have come to serve yet.
		if b, err := io.ReadAll(n); err != nil || len(b) > 0 {
			panic(fmt.Sprint("the server answered ", b, err))
		}
		n.Close()
		c.Process.Kill()
		c.Wait()
		mk.Mark(fmt.Sprintf("t%d", i), false)
		if i == 9 || i == 49 {
			kb, files := recorder()
			out += fmt.Sprintf(" %s %d", kb, files)
		}
	}
	fmt.Println(out)
}
