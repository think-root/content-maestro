package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-co-op/gocron"
)

// ShutdownTimeout lets a publication that is already running finish. It must stay
// below stop_grace_period in docker-compose.app.yml, or Docker kills the process first.
const ShutdownTimeout = 120 * time.Second

// Serve handles requests until ctx is cancelled. It then calls stopJobs, which must
// return when the running jobs are done, and only after that stops the server:
// connectors download the images of a running publication from it.
func Serve(ctx context.Context, ln net.Listener, handler http.Handler, stopJobs func(), timeout time.Duration) error {
	srv := &http.Server{Handler: handler}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	jobsDone := make(chan struct{})
	go func() {
		defer close(jobsDone)
		stopJobs()
	}()
	var jobsErr error
	select {
	case <-jobsDone:
	case <-shutdownCtx.Done():
		jobsErr = errors.New("a running job was interrupted by the shutdown")
	}

	if err := srv.Shutdown(shutdownCtx); err != nil && jobsErr == nil {
		return fmt.Errorf("a running request was interrupted by the shutdown: %w", err)
	}
	return jobsErr
}

// StopSchedulers stops all schedulers at once, so that none of them starts a new
// job while another one is finishing, and waits for the running jobs
func StopSchedulers(schedulers map[string]*gocron.Scheduler) {
	var wg sync.WaitGroup
	for _, s := range schedulers {
		wg.Add(1)
		go func(s *gocron.Scheduler) {
			defer wg.Done()
			s.Stop()
		}(s)
	}
	wg.Wait()
}
