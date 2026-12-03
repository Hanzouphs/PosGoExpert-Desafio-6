package loadtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Doer performs one HTTP call. *http.Client implements it.
// The runner records the result of this call and does not follow redirects itself.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Report aggregates one finished load test.
// Status200 counts only HTTP 200. Any other status is in OtherStatuses.
// NetworkErrors counts attempts that produced no usable HTTP status.
type Report struct {
	Duration      time.Duration
	Total         int
	Status200     int
	OtherStatuses map[int]int
	NetworkErrors int
}

type outcome struct {
	statusCode int
	err        error
}

// Run performs exactly requests GET calls to rawURL.
// At most concurrency calls are in flight. When concurrency is greater than
// requests, the extra workers are not started. The attempt count stays equal
// to requests.
func Run(ctx context.Context, doer Doer, rawURL string, requests, concurrency int) (Report, error) {
	if err := validateRun(doer, requests, concurrency); err != nil {
		return Report{}, err
	}

	workers := concurrency
	if workers > requests {
		workers = requests
	}

	jobs := make(chan struct{}, requests)
	results := make(chan outcome, requests)
	started := time.Now()

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				results <- execute(ctx, doer, rawURL)
			}
		}()
	}

	for range requests {
		jobs <- struct{}{}
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	report := Report{OtherStatuses: make(map[int]int)}
	for result := range results {
		report.Total++
		switch {
		case result.err != nil:
			report.NetworkErrors++
		case result.statusCode == http.StatusOK:
			report.Status200++
		default:
			report.OtherStatuses[result.statusCode]++
		}
	}
	report.Duration = time.Since(started)

	if report.Total != requests {
		return Report{}, fmt.Errorf("expected %d results, got %d", requests, report.Total)
	}
	return report, nil
}

func validateRun(doer Doer, requests, concurrency int) error {
	if doer == nil {
		return errors.New("doer is required")
	}
	if requests <= 0 {
		return errors.New("requests must be positive")
	}
	if concurrency <= 0 {
		return errors.New("concurrency must be positive")
	}
	return nil
}

func execute(ctx context.Context, doer Doer, rawURL string) outcome {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return outcome{err: err}
	}

	resp, err := doer.Do(req)
	if resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	if err != nil {
		return outcome{err: err}
	}
	if resp == nil {
		return outcome{err: errors.New("empty response")}
	}
	return outcome{statusCode: resp.StatusCode}
}
