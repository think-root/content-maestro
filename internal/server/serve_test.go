package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/go-co-op/gocron"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func TestServeKeepsAnsweringUntilRunningJobIsDone(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	s := gocron.NewScheduler(time.UTC)
	if _, err := s.Every(time.Hour).Do(func() {
		close(started)
		<-release
	}); err != nil {
		t.Fatal(err)
	}
	s.StartAsync()
	idle := gocron.NewScheduler(time.UTC) // a disabled cron is never started
	<-started

	ln := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served := make(chan error, 1)
	go func() {
		served <- Serve(ctx, ln, okHandler(), func() {
			StopSchedulers(map[string]*gocron.Scheduler{"message": s, "collect": idle})
		}, 5*time.Second)
	}()
	cancel()

	select {
	case err := <-served:
		t.Fatalf("server stopped before the job finished: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	resp, err := http.Get("http://" + ln.Addr().String())
	if err != nil {
		t.Fatalf("images must stay available while a job is running: %v", err)
	}
	resp.Body.Close()

	close(release)
	if err := <-served; err != nil {
		t.Errorf("clean shutdown returned %v", err)
	}
	if conn, err := net.Dial("tcp", ln.Addr().String()); err == nil {
		conn.Close()
		t.Error("server still accepts requests after the shutdown")
	}
}

func TestServeWaitsForRunningRequest(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	ln := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served, body := make(chan error, 1), make(chan string, 1)
	go func() {
		served <- Serve(ctx, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-release
			io.WriteString(w, "published")
		}), func() {}, 5*time.Second)
	}()
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			body <- err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		body <- string(b)
	}()
	<-started
	cancel()

	select {
	case err := <-served:
		t.Fatalf("server stopped before the request finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if got := <-body; got != "published" {
		t.Errorf("running request got %q, want it to finish", got)
	}
	if err := <-served; err != nil {
		t.Errorf("clean shutdown returned %v", err)
	}
}

func TestServeReportsInterruptedJob(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := Serve(ctx, listen(t), okHandler(), func() { <-release }, 50*time.Millisecond); err == nil {
		t.Error("want an error when a job does not finish in time")
	}
}
