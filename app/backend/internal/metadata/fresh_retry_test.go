package metadata

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// hangServer answers every request but the one numbered hang, counted from 1.
func hangServer(t *testing.T, hang int32) (*httptest.Server, *atomic.Int32, chan struct{}) {
	t.Helper()
	var asked atomic.Int32
	closed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only a server that has read the whole request notices the client leaving.
		_, _ = io.Copy(io.Discard, r.Body)
		if asked.Add(1) == hang {
			<-r.Context().Done()
			close(closed)
			return
		}
		_, _ = io.WriteString(w, "answer")
	}))
	t.Cleanup(srv.Close)
	return srv, &asked, closed
}

// read asks once and returns the answer.
func read(t *testing.T, c *http.Client, url string) string {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func retryClient(srv *httptest.Server, wait time.Duration) *http.Client {
	host := strings.Split(strings.TrimPrefix(srv.URL, "http://"), ":")[0]
	return &http.Client{Timeout: 5 * time.Second, Transport: &freshRetry{next: &http.Transport{}, host: host, wait: wait}}
}

func TestFreshRetryAsksAgainWhenAKeptConnectionHangs(t *testing.T) {
	srv, asked, closed := hangServer(t, 2)
	c := retryClient(srv, 50*time.Millisecond)
	read(t, c, srv.URL) // leaves a connection behind
	if got := read(t, c, srv.URL); got != "answer" || asked.Load() != 3 {
		t.Fatalf("got %q after %d requests, want the answer on the third", got, asked.Load())
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the hung connection was not closed")
	}
}

// A slow server is asked once on a new connection, and waited for when a read
// on a kept one is repeated.
func TestFreshRetryWaitsForASlowServer(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, "slow")
	}))
	defer srv.Close()
	c := retryClient(srv, 50*time.Millisecond)
	for i, want := range []int32{1, 3} {
		if got := read(t, c, srv.URL); got != "slow" || asked.Load() != want {
			t.Fatalf("read %d: got %q after %d requests, want %d", i+1, got, asked.Load(), want)
		}
	}
}

// The body may take longer than the first try's limit once the answer began.
func TestFreshRetryLeavesALongAnswerAlone(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = io.WriteString(w, "first ")
		w.(http.Flusher).Flush()
		time.Sleep(400 * time.Millisecond)
		_, _ = io.WriteString(w, "last")
	}))
	defer srv.Close()
	c := retryClient(srv, 200*time.Millisecond)
	read(t, c, srv.URL)
	if got := read(t, c, srv.URL); got != "first last" || asked.Load() != 2 {
		t.Fatalf("got %q after %d requests", got, asked.Load())
	}
}

func TestFreshRetryNeverRepeatsAWrite(t *testing.T) {
	srv, asked, _ := hangServer(t, 2)
	c := retryClient(srv, 50*time.Millisecond)
	read(t, c, srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, strings.NewReader("x"))
	if resp, err := c.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("a write was answered, so it was sent twice")
	}
	if asked.Load() != 2 {
		t.Fatalf("the server was asked %d times, want the read and one write", asked.Load())
	}
}
