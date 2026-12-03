package loadtest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Hanzouphs/PosGoExpert-Desafio-6/internal/loadtest"
)

func TestRunRejectsInvalidInput(t *testing.T) {
	doer := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("Do não deveria ser chamado")
		return nil, nil
	})

	cases := []struct {
		name        string
		doer        loadtest.Doer
		requests    int
		concurrency int
	}{
		{name: "doer nil", requests: 1, concurrency: 1},
		{name: "requests zero", doer: doer, requests: 0, concurrency: 1},
		{name: "concurrency zero", doer: doer, requests: 1, concurrency: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadtest.Run(context.Background(), tc.doer, "http://example.com", tc.requests, tc.concurrency)
			if err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}

func TestRunCountsEachStatusAndNetworkError(t *testing.T) {
	steps := []struct {
		status int
		err    error
	}{
		{status: http.StatusOK},
		{status: http.StatusNotFound},
		{err: errors.New("dial tcp: connection refused")},
		{status: http.StatusOK},
		{status: http.StatusInternalServerError},
		{status: http.StatusCreated},
	}
	doer := &scriptDoer{steps: steps}

	report, err := loadtest.Run(context.Background(), doer, "http://service.test/health", len(steps), 3)
	if err != nil {
		t.Fatal(err)
	}

	if report.Total != len(steps) || doer.calls.Load() != int32(len(steps)) {
		t.Fatalf("total = %d, chamadas = %d, queria %d", report.Total, doer.calls.Load(), len(steps))
	}
	if report.Status200 != 2 {
		t.Fatalf("HTTP 200 = %d, queria 2", report.Status200)
	}
	if report.NetworkErrors != 1 {
		t.Fatalf("erros de rede = %d, queria 1", report.NetworkErrors)
	}
	if report.OtherStatuses[http.StatusNotFound] != 1 ||
		report.OtherStatuses[http.StatusInternalServerError] != 1 ||
		report.OtherStatuses[http.StatusCreated] != 1 {
		t.Fatalf("distribuição = %v", report.OtherStatuses)
	}
	if _, ok := report.OtherStatuses[http.StatusOK]; ok {
		t.Fatal("HTTP 200 não entra na distribuição de outros status")
	}
	for _, method := range doer.methods {
		if method != http.MethodGet {
			t.Fatalf("método %s, queria GET", method)
		}
	}
	for _, rawURL := range doer.urls {
		if rawURL != "http://service.test/health" {
			t.Fatalf("URL %s", rawURL)
		}
	}
}

func TestRunTreatsResponseWithErrorAsNetworkError(t *testing.T) {
	body := &trackingBody{Reader: strings.NewReader("redirect")}
	doer := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusFound,
			Body:       body,
			Header:     make(http.Header),
		}, errors.New("stopped after 10 redirects")
	})

	report, err := loadtest.Run(context.Background(), doer, "http://example.com", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if report.NetworkErrors != 1 || report.Status200 != 0 || len(report.OtherStatuses) != 0 {
		t.Fatalf("relatório = %+v", report)
	}
	if !body.closed || body.read == 0 {
		t.Fatalf("body lido=%d fechado=%v", body.read, body.closed)
	}
}

func TestRunCancelledContextCountsNetworkErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	doer := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, r.Context().Err()
	})

	report, err := loadtest.Run(ctx, doer, "http://example.com", 5, 2)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 5 || report.NetworkErrors != 5 || report.Status200 != 0 {
		t.Fatalf("relatório = %+v", report)
	}
}

func TestRunFollowsRedirectAndCountsFinalStatus(t *testing.T) {
	var starts, finals atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/final", func(w http.ResponseWriter, r *http.Request) {
		finals.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		starts.Add(1)
		http.Redirect(w, r, "/final", http.StatusMovedPermanently)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	report, err := loadtest.Run(context.Background(), testClient(), server.URL+"/start", 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	if starts.Load() != 4 || finals.Load() != 4 {
		t.Fatalf("hops start=%d final=%d", starts.Load(), finals.Load())
	}
	if report.Total != 4 || report.Status200 != 4 || report.NetworkErrors != 0 || len(report.OtherStatuses) != 0 {
		t.Fatalf("relatório = %+v, outros = %v", report, report.OtherStatuses)
	}
}

func TestRunCountsTooManyRedirectsAsNetworkError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Path, http.StatusFound)
	}))
	defer server.Close()

	report, err := loadtest.Run(context.Background(), testClient(), server.URL, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 2 || report.NetworkErrors != 2 || len(report.OtherStatuses) != 0 {
		t.Fatalf("relatório = %+v, outros = %v", report, report.OtherStatuses)
	}
}

func TestRunKeepsConcurrencyAndExactCount(t *testing.T) {
	cases := []struct {
		requests    int
		concurrency int
	}{
		{requests: 12, concurrency: 3},
		{requests: 4, concurrency: 20},
	}

	for _, tc := range cases {
		name := fmt.Sprintf("requests-%d-concurrency-%d", tc.requests, tc.concurrency)
		t.Run(name, func(t *testing.T) {
			inFlight := tc.concurrency
			if inFlight > tc.requests {
				inFlight = tc.requests
			}

			var current, maxSeen, hits atomic.Int32
			started := make(chan struct{}, tc.requests)
			release := make(chan struct{})
			var releaseOnce sync.Once
			finish := func() { releaseOnce.Do(func() { close(release) }) }

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				now := current.Add(1)
				for {
					seen := maxSeen.Load()
					if now <= seen || maxSeen.CompareAndSwap(seen, now) {
						break
					}
				}
				started <- struct{}{}
				<-release
				current.Add(-1)
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()
			defer finish()

			go func() {
				for range inFlight {
					<-started
				}
				finish()
			}()

			report, err := loadtest.Run(context.Background(), testClient(), server.URL, tc.requests, tc.concurrency)
			if err != nil {
				t.Fatal(err)
			}
			if int(hits.Load()) != tc.requests || report.Total != tc.requests || report.Status200 != tc.requests {
				t.Fatalf("hits=%d relatório=%+v", hits.Load(), report)
			}
			if int(maxSeen.Load()) != inFlight {
				t.Fatalf("pico de concorrência = %d, queria %d", maxSeen.Load(), inFlight)
			}
		})
	}
}

func testClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        32,
			MaxIdleConnsPerHost: 32,
		},
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) Do(r *http.Request) (*http.Response, error) {
	return f(r)
}

type scriptDoer struct {
	steps []struct {
		status int
		err    error
	}
	calls   atomic.Int32
	mu      sync.Mutex
	methods []string
	urls    []string
}

func (s *scriptDoer) Do(r *http.Request) (*http.Response, error) {
	n := int(s.calls.Add(1)) - 1
	s.mu.Lock()
	s.methods = append(s.methods, r.Method)
	s.urls = append(s.urls, r.URL.String())
	s.mu.Unlock()

	step := s.steps[n]
	if step.err != nil {
		return nil, step.err
	}
	return &http.Response{
		StatusCode: step.status,
		Body:       io.NopCloser(strings.NewReader("ok")),
		Header:     make(http.Header),
	}, nil
}

type trackingBody struct {
	io.Reader
	read   int
	closed bool
}

func (b *trackingBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err
}

func (b *trackingBody) Close() error {
	b.closed = true
	return nil
}
