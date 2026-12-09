package main

import (
	"context"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestServeReturnsListenError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	var syncDone atomic.Bool
	server := &http.Server{Addr: listener.Addr().String(), Handler: http.NotFoundHandler()}
	done := make(chan error, 1)
	go func() {
		done <- serve(context.Background(), server, func(ctx context.Context) {
			<-ctx.Done()
			syncDone.Store(true)
		})
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("serve returned nil for an address already in use")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after the listener failed")
	}
	if !syncDone.Load() {
		t.Error("serve returned before the sync loop stopped")
	}
}

func TestServeWaitsForSyncOnShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	var syncDone atomic.Bool
	server := &http.Server{Addr: "127.0.0.1:0", Handler: http.NotFoundHandler()}
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, server, func(ctx context.Context) {
			close(started)
			<-ctx.Done()
			// A sync tick still finishing its sync_runs rows after the signal.
			time.Sleep(200 * time.Millisecond)
			syncDone.Store(true)
		})
	}()
	<-started
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve = %v, want nil on a clean shutdown", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after shutdown")
	}
	if !syncDone.Load() {
		t.Error("serve returned before the sync loop finished")
	}
}
