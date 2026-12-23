package server

import (
	"io"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"
)

func TestStartReturnsAfterInFlightRequestsFinish(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	entered, release := make(chan struct{}), make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/up", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "done")
	})
	s := &Server{Server: &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: time.Second}}
	started := make(chan error, 1)
	go func() { started <- s.Start() }()

	client := &http.Client{Timeout: 10 * time.Second}
	get := func(path string) (string, error) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+path, nil)
		if err != nil {
			return "", err
		}
		res, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		return string(b), err
	}
	for i := 0; ; i++ {
		if _, err := get("/up"); err == nil {
			break
		} else if i == 100 {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	type answer struct {
		body string
		err  error
	}
	answered := make(chan answer, 1)
	go func() {
		body, err := get("/slow")
		answered <- answer{body, err}
	}()
	<-entered
	// Start has registered its signal handler by the time it serves, so this does not kill the test.
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-started:
		t.Fatalf("Start returned %v while a request was running", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if a := <-answered; a.err != nil || a.body != "done" {
		t.Fatalf("in-flight request got %q, %v", a.body, a.err)
	}
	if err := <-started; err != nil {
		t.Fatalf("a shutdown is not an error: %v", err)
	}
}
