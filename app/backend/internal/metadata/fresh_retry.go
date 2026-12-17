package metadata

import (
	"context"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"
)

// tmdbHost is where freshRetry applies: the one source whose answer times
// were measured.
const tmdbHost = "api.themoviedb.org"

// tmdbFirstTry is how long a TMDB read may wait for an answer on a connection
// kept from an earlier request. Over 491 lookups on one home line, 99 in 100
// were answered within 1.3 seconds and the rest of the answers came within
// 1.5; the others hung until the timeout, on a connection that was dead.
const tmdbFirstTry = 1300 * time.Millisecond

// freshRetry gives up on a read sent down a kept connection that host has not
// answered within wait, and asks once more on a new one. A read on a new
// connection has only the caller's own time limit, so a slow server or line
// is still waited for.
type freshRetry struct {
	next *http.Transport
	host string
	wait time.Duration
}

func newFreshRetry(t *http.Transport) *freshRetry {
	return &freshRetry{next: t, host: tmdbHost, wait: tmdbFirstTry}
}

func (f *freshRetry) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.URL.Hostname() != f.host {
		return f.next.RoundTrip(req)
	}
	ctx, cancel := context.WithCancel(req.Context())
	var clock atomic.Pointer[time.Timer]
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(c httptrace.GotConnInfo) {
		var t *time.Timer
		if c.Reused {
			t = time.AfterFunc(f.wait, cancel)
		}
		// The transport itself can move on from a kept connection that was closed.
		if old := clock.Swap(t); old != nil {
			old.Stop()
		}
	}})
	resp, err := f.next.RoundTrip(req.Clone(ctx))
	if t := clock.Load(); t == nil || t.Stop() {
		if err != nil {
			cancel()
			return nil, err
		}
		resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
		return resp, nil
	}
	if err == nil {
		_ = resp.Body.Close() // answered just as the time ran out
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	// The other kept connections have been quiet too, so none is used again.
	f.next.CloseIdleConnections()
	return f.next.RoundTrip(req)
}

// cancelBody ends the request's context once its answer has been read.
type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error {
	defer b.cancel()
	return b.ReadCloser.Close()
}
