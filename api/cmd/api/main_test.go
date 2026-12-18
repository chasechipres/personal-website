package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/chasechipres/personal-website/api/internal/config"
	"github.com/chasechipres/personal-website/api/internal/server"
)

func TestHealthcheck(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, config.Config{ShutdownTimeout: time.Second}, server.Options{}, ln)
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())

	if err := healthcheck(":" + port); err != nil {
		t.Fatalf("healthy server reported unhealthy: %v", err)
	}
	cancel()
	<-done
	if err := healthcheck(":" + port); err == nil {
		t.Fatal("stopped server reported healthy")
	}
	if err := healthcheck("no-port"); err == nil {
		t.Fatal("bad address accepted")
	}
}

// The server answers while running and run returns cleanly once its context is cancelled,
// letting a request that's already in flight finish first.
func TestRunGracefulShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cfg := config.Config{ShutdownTimeout: 5 * time.Second}
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg, server.Options{}, ln) }()

	url := "http://" + ln.Addr().String() + "/api/health"
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health: got %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return after cancel")
	}

	if _, err := http.Get(url); err == nil {
		t.Fatal("server still accepting requests after shutdown")
	}
}
