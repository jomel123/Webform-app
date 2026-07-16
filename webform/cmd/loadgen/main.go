package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	baseURL := flag.String("url", "http://localhost:8080", "API base URL")
	formID := flag.String("form", "", "Form ID to submit to (required)")
	concurrency := flag.Int("c", 50, "Concurrent workers")
	total := flag.Int("n", 1000, "Total submissions to send")
	flag.Parse()

	if *formID == "" {
		fmt.Println("error: -form is required")
		flag.Usage()
		return
	}

	submitURL := fmt.Sprintf("%s/public/forms/%s/submit", *baseURL, *formID)

	var success, failed, rateLimited atomic.Int64
	start := time.Now()

	jobs := make(chan int, *concurrency*2)
	var wg sync.WaitGroup

	for i := 0; i < *concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			client := &http.Client{Timeout: 10 * time.Second}
			for job := range jobs {
				payload := map[string]any{
					"email": fmt.Sprintf("user%d-%d@loadtest.example", workerID, job),
					"name":  fmt.Sprintf("Load User %d", job),
				}
				body, _ := json.Marshal(payload)

				req, err := http.NewRequest(http.MethodPost, submitURL, bytes.NewReader(body))
				if err != nil {
					failed.Add(1)
					continue
				}
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Idempotency-Key", fmt.Sprintf("load-%d-%d", workerID, job))

				resp, err := client.Do(req)
				if err != nil {
					failed.Add(1)
					continue
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()

				switch resp.StatusCode {
				case http.StatusCreated:
					success.Add(1)
				case http.StatusTooManyRequests:
					rateLimited.Add(1)
				default:
					failed.Add(1)
				}
			}
		}(i)
	}

	for i := 0; i < *total; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	elapsed := time.Since(start)
	fmt.Printf("Load test complete in %v\n", elapsed)
	fmt.Printf("  Total:        %d\n", *total)
	fmt.Printf("  Success:      %d\n", success.Load())
	fmt.Printf("  Rate limited: %d\n", rateLimited.Load())
	fmt.Printf("  Failed:       %d\n", failed.Load())
	fmt.Printf("  Throughput:   %.0f req/s\n", float64(*total)/elapsed.Seconds())
}
