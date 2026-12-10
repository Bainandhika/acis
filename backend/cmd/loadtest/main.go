package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	baseURL := flag.String("url", "http://localhost:8080", "ACIS API base URL")
	concurrency := flag.Int("c", 20, "Number of concurrent goroutines")
	duration := flag.Duration("d", 15*time.Second, "Load test duration")
	token := flag.String("token", "", "Optional Bearer JWT (leave empty to auto-mint via /api/v1/dev/demo-session)")
	flag.Parse()

	client := &http.Client{Timeout: 10 * time.Second}

	jwtToken := *token
	if jwtToken == "" {
		var err error
		jwtToken, err = fetchDemoToken(client, *baseURL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to obtain demo JWT: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Obtained ephemeral ES256 demo JWT via /api/v1/dev/demo-session")
	}

	walletID, err := firstWalletID(client, *baseURL, jwtToken)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to fetch demo wallet: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Running load test against %s (%d workers for %s)...\n", *baseURL, *concurrency, *duration)

	stopAt := time.Now().Add(*duration)
	var totalReqs, errReqs atomic.Int64
	var mu sync.Mutex
	latencies := make([]time.Duration, 0, 4096)

	var wg sync.WaitGroup
	for w := 0; w < *concurrency; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			localLat := make([]time.Duration, 0, 256)
			iter := 0
			for time.Now().Before(stopAt) {
				iter++
				var req *http.Request
				var reqErr error

				// Mix: 70% cached reads (wallets + notifications), 20% transaction reads, 10% writes (income/expense balanced)
				switch iter % 10 {
				case 0:
					txType := "income"
					if (iter/10)%2 == 1 {
						txType = "expense"
					}
					body, _ := json.Marshal(map[string]any{
						"wallet_id":   walletID,
						"type":        txType,
						"amount":      1000,
						"description": fmt.Sprintf("loadtest worker-%d", workerID),
					})
					req, reqErr = http.NewRequest(http.MethodPost, *baseURL+"/api/v1/transaction", bytes.NewReader(body))
				case 1, 2:
					req, reqErr = http.NewRequest(http.MethodGet, *baseURL+"/api/v1/notifications", nil)
				case 3, 4:
					now := time.Now()
					req, reqErr = http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/transaction?year=%d&month=%d", *baseURL, now.Year(), int(now.Month())), nil)
				default:
					req, reqErr = http.NewRequest(http.MethodGet, *baseURL+"/api/v1/family/wallets", nil)
				}

				if reqErr != nil {
					errReqs.Add(1)
					continue
				}
				req.Header.Set("Authorization", "Bearer "+jwtToken)
				req.Header.Set("Content-Type", "application/json")

				start := time.Now()
				resp, doErr := client.Do(req)
				elapsed := time.Since(start)
				totalReqs.Add(1)

				if doErr != nil {
					errReqs.Add(1)
					continue
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode >= 400 {
					errReqs.Add(1)
				}
				localLat = append(localLat, elapsed)
			}

			mu.Lock()
			latencies = append(latencies, localLat...)
			mu.Unlock()
		}(w)
	}

	wg.Wait()

	total := totalReqs.Load()
	errs := errReqs.Load()
	rps := float64(total) / duration.Seconds()

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50, p95, p99 := percentile(latencies, 0.50), percentile(latencies, 0.95), percentile(latencies, 0.99)

	fmt.Println("\n--- ACIS Load Test Summary ---")
	fmt.Printf("Total Requests : %d\n", total)
	fmt.Printf("Errors         : %d (%.2f%%)\n", errs, safePct(errs, total))
	fmt.Printf("Throughput     : %.2f req/sec\n", rps)
	fmt.Printf("Latency p50    : %s\n", p50.Round(time.Microsecond))
	fmt.Printf("Latency p95    : %s\n", p95.Round(time.Microsecond))
	fmt.Printf("Latency p99    : %s\n", p99.Round(time.Microsecond))
}

func fetchDemoToken(client *http.Client, baseURL string) (string, error) {
	resp, err := client.Post(baseURL+"/api/v1/dev/demo-session", "application/json", bytes.NewBufferString(`{"role":"admin"}`))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.AccessToken, nil
}

func firstWalletID(client *http.Client, baseURL, token string) (string, error) {
	req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/family/wallets", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Data) == 0 {
		return "", fmt.Errorf("no wallets found in demo family")
	}
	return out.Data[0].ID, nil
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	return sorted[idx]
}

func safePct(part, total int64) float64 {
	if total == 0 {
		return 0
	}
	return (float64(part) / float64(total)) * 100
}
