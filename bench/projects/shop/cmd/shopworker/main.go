// Command shopworker does the jobs the server queues. It runs for the whole test run.
package main

import (
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	log.SetFlags(log.Lshortfile)
	base := "http://" + os.Getenv("SHOP_ADDR")
	for {
		step(base)
		time.Sleep(15 * time.Millisecond)
	}
}

func get(address string) string {
	resp, err := http.Get(address)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func step(base string) {
	job := get(base + "/jobs/next")
	if job == "" {
		return
	}
	kind, arg, _ := strings.Cut(job, "/")
	result := work(kind, arg)
	get(base + "/jobs/done?job=" + url.QueryEscape(job) + "&result=" + url.QueryEscape(result))
}

func work(kind, arg string) string {
	switch kind {
	case "email":
		return email(arg)
	case "resize":
		return resize(arg)
	}
	return "unknown job"
}

func email(to string) string { return "mail sent to " + to }

func resize(width string) string {
	n, _ := strconv.Atoi(width)
	return "resized to " + strconv.Itoa(n/2)
}
