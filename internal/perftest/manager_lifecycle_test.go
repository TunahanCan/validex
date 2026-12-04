package perftest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestManagerCapacityWaitCancellationAndCompletedRunPruning(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-release:
			response.WriteHeader(http.StatusNoContent)
		case <-request.Context().Done():
		}
	}))
	defer server.Close()

	manager := NewManager(ManagerOptions{Limits: Limits{MaxRuns: 1}})
	defer manager.Close()
	firstID, err := manager.Start(context.Background(), basePlan(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first run did not start")
	}

	waitContext, cancelWait := context.WithCancel(context.Background())
	cancelWait()
	if _, err := manager.Wait(waitContext, firstID); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Wait() error = %v", err)
	}
	if _, err := manager.Start(context.Background(), basePlan(server.URL)); !errors.Is(err, ErrRunCapacity) {
		t.Fatalf("Start() at capacity error = %v", err)
	}

	close(release)
	if _, err := manager.Wait(context.Background(), firstID); err != nil {
		t.Fatal(err)
	}
	replacementID, err := manager.Start(context.Background(), basePlan(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Wait(context.Background(), replacementID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Snapshot(firstID); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("pruned run Snapshot() error = %v", err)
	}
}

func TestManagerReportBudgetEvictsOldestCompletedRun(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	manager := NewManager(ManagerOptions{Limits: Limits{MaxRetainedReportBytes: 1}})
	defer manager.Close()
	firstID, err := manager.Start(context.Background(), basePlan(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Wait(context.Background(), firstID); err != nil {
		t.Fatal(err)
	}
	secondID, err := manager.Start(context.Background(), basePlan(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Wait(context.Background(), secondID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Snapshot(firstID); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("evicted run Snapshot() error = %v", err)
	}
	if _, err := manager.Snapshot(secondID); err != nil {
		t.Fatalf("newest run was not retained: %v", err)
	}
}

func TestManagerCloseIsIdempotentCancelsRunsAndRejectsStart(t *testing.T) {
	started := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-request.Context().Done()
	}))
	defer server.Close()

	manager := NewManager(ManagerOptions{})
	runID, err := manager.Start(context.Background(), basePlan(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("run did not start")
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != StatusCanceled {
		t.Fatalf("closed run status = %q, want %q", report.Status, StatusCanceled)
	}
	if _, err := manager.Start(context.Background(), basePlan(server.URL)); !errors.Is(err, ErrManagerClosed) {
		t.Fatalf("Start() after Close() error = %v", err)
	}
}
