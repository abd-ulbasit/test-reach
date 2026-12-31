// Package jobs holds work for later: a queue for the worker, timers and a loop.
package jobs

import (
	"log"
	"net/http"
	"sync"
	"time"

	"example.com/shop/internal/web"
)

var (
	mu      sync.Mutex
	pending []string
	done    = map[string]string{}
)

// Register adds the job routes and starts the loop that runs for the whole life of the server.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/jobs/add", add)
	web.Serve(mux, "/jobs/next", next)
	web.Serve(mux, "/jobs/done", finish)
	web.Serve(mux, "/jobs/result", result)
	web.Serve(mux, "/remind", remind)
	web.Serve(mux, "/stats", stats)
	web.Serve(mux, "/heartbeat", heartbeat)
	go loop()
}

// add queues a job "kind/argument" under its own name.
func add(r *http.Request) (any, error) {
	job := r.URL.Query().Get("job")
	mu.Lock()
	defer mu.Unlock()
	delete(done, job)
	pending = append(pending, job)
	return "queued", nil
}

func next(*http.Request) (any, error) {
	mu.Lock()
	defer mu.Unlock()
	if len(pending) == 0 {
		return "", nil
	}
	job := pending[0]
	pending = pending[1:]
	return job, nil
}

func finish(r *http.Request) (any, error) {
	store(r.URL.Query().Get("job"), r.URL.Query().Get("result"))
	return "ok", nil
}

func store(key, value string) {
	mu.Lock()
	defer mu.Unlock()
	done[key] = value
}

func result(r *http.Request) (any, error) {
	mu.Lock()
	defer mu.Unlock()
	return done[r.URL.Query().Get("job")], nil
}

// remind does its work after the request has been answered.
func remind(r *http.Request) (any, error) {
	who := r.URL.Query().Get("who")
	store("remind/"+who, "")
	time.AfterFunc(100*time.Millisecond, func() { deliver(who) })
	return "scheduled", nil
}

func deliver(who string) {
	log.Printf("reminding %s", who)
	store("remind/"+who, "reminded "+who)
}
