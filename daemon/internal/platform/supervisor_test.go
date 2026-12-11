package platform

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestServeShutdownWaitsForCancelledWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	workers := &sync.WaitGroup{}
	release := make(chan struct{})
	defer close(release)
	workers.Go(func() {
		<-ctx.Done()
		<-release
	})
	stopped := make(chan struct{})
	go func() {
		stopServeWorkers(cancel, deps{workers: workers})
		close(stopped)
	}()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("shutdown did not cancel the workers")
	}
	select {
	case <-stopped:
		t.Fatal("shutdown returned before the worker finished")
	default:
	}
	release <- struct{}{}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not join the finished worker")
	}
}

func TestStopCancelsBeforeLifecycleActionFinishes(t *testing.T) {
	supervisor := NewSupervisor(SupervisorOptions{})
	if !supervisor.begin() {
		t.Fatal("could not begin lifecycle action")
	}
	if supervisor.begin() {
		t.Fatal("a second lifecycle action was accepted")
	}
	cancelled := make(chan struct{})
	supervisor.setRun(func() {
		close(cancelled)
		supervisor.clearRun()
	})
	stopped := make(chan error, 1)
	go func() { stopped <- supervisor.Stop() }()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("Stop waited for the action before cancelling")
	}
	select {
	case err := <-stopped:
		t.Errorf("Stop returned during a lifecycle action: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	supervisor.end()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Stop did not finish after the lifecycle action")
	}
	select {
	case <-cancelled:
	default:
		t.Fatal("Stop did not cancel the daemon")
	}
}
