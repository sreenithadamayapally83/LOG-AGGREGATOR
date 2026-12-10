package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
)

type MetricsStore struct {
	mu           sync.Mutex
	TotalLogs    int     `json:"total_logs"`
	FailureCount int     `json:"failure_count"`
	P50Latency   float64 `json:"p50_latency_ms"`
	P95Latency   float64 `json:"p95_latency_ms"`
	P99Latency   float64 `json:"p99_latency_ms"`
}

var globalMetrics MetricsStore

func parseLogLine(line string) (status string, latency int, ok bool) {
	parts := strings.Split(line, " | ")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "STATUS:") {
			status = strings.TrimPrefix(part, "STATUS:")
		} else if strings.HasPrefix(part, "LATENCY:") {
			latStr := strings.TrimSuffix(strings.TrimPrefix(part, "LATENCY:"), "ms")
			if v, err := strconv.Atoi(latStr); err == nil && v >= 0 {
				latency = v
				ok = true
			}
		}
	}
	return status, latency, ok && status != ""
}

func worker(jobs <-chan string, latenciesChan chan<- int, failuresChan chan<- int, wg *sync.WaitGroup) {
	defer wg.Done()
	for line := range jobs {
		status, latency, ok := parseLogLine(line)
		if !ok {
			continue
		}
		latenciesChan <- latency
		if status == "REJECTED" || status == "FAILURE" {
			failuresChan <- 1
		}
	}
}

func processLogFile(filePath string, numWorkers int) (MetricsStore, time.Duration, error) {
	start := time.Now()
	file, err := os.Open(filePath)
	if err != nil {
		return MetricsStore{}, 0, err
	}
	defer file.Close()

	jobs := make(chan string, 10000)
	latenciesChan := make(chan int, 10000)
	failuresChan := make(chan int, 10000)

	var workerWg sync.WaitGroup
	for i := 0; i < numWorkers; i++ {
		workerWg.Add(1)
		go worker(jobs, latenciesChan, failuresChan, &workerWg)
	}

	var allLatencies []int
	var failureCount int
	var collectorWg sync.WaitGroup
	collectorWg.Add(2)

	go func() {
		defer collectorWg.Done()
		for lat := range latenciesChan {
			allLatencies = append(allLatencies, lat)
		}
	}()

	go func() {
		defer collectorWg.Done()
		for range failuresChan {
			failureCount++
		}
	}()

	totalLogs := 0
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		jobs <- scanner.Text()
		totalLogs++
	}
	close(jobs)

	workerWg.Wait()
	close(latenciesChan)
	close(failuresChan)
	collectorWg.Wait()

	sort.Ints(allLatencies)
	n := len(allLatencies)
	var p50, p95, p99 float64
	if n > 0 {
		p50 = float64(allLatencies[int(float64(n)*0.50)])
		p95 = float64(allLatencies[int(float64(n)*0.95)])
		p99 = float64(allLatencies[int(float64(n)*0.99)])
	}

	result := MetricsStore{
		TotalLogs:    totalLogs,
		FailureCount: failureCount,
		P50Latency:   p50,
		P95Latency:   p95,
		P99Latency:   p99,
	}
	return result, time.Since(start), scanner.Err()
}

func startRESTAPI() {
	http.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		globalMetrics.mu.Lock()
		defer globalMetrics.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(globalMetrics)
	})
	fmt.Println("--> REST API live at http://localhost:8080/metrics")
	http.ListenAndServe(":8080", nil)
}

func persistToPostgres(m MetricsStore) {
	connStr := os.Getenv("POSTGRES_DSN")
	if connStr == "" {
		connStr = "user=postgres password=postgres dbname=postgres sslmode=disable"
	}
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		fmt.Printf("--> [WARN] Could not connect to PostgreSQL: %v\n", err)
		return
	}
	defer db.Close()

	createTableQuery := `
	CREATE TABLE IF NOT EXISTS ingestion_metrics (
		id SERIAL PRIMARY KEY,
		timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		total_logs INT,
		failure_count INT,
		p50_latency FLOAT,
		p95_latency FLOAT,
		p99_latency FLOAT
	);`
	if _, err := db.Exec(createTableQuery); err != nil {
		fmt.Printf("--> [WARN] Could not create table: %v\n", err)
		return
	}

	insertQuery := `
	INSERT INTO ingestion_metrics (total_logs, failure_count, p50_latency, p95_latency, p99_latency)
	VALUES ($1, $2, $3, $4, $5)`

	if _, err := db.Exec(insertQuery, m.TotalLogs, m.FailureCount, m.P50Latency, m.P95Latency, m.P99Latency); err != nil {
		fmt.Printf("--> [WARN] Failed to insert metrics: %v\n", err)
	} else {
		fmt.Println("--> [SUCCESS] Metrics successfully persisted to PostgreSQL.")
	}
}

func main() {
	go startRESTAPI()

	res, duration, err := processLogFile("transactions.log", 10)
	if err != nil {
		fmt.Println("Error opening transactions.log. Run generator/generator.go first!")
		return
	}

	globalMetrics.mu.Lock()
	globalMetrics.TotalLogs = res.TotalLogs
	globalMetrics.FailureCount = res.FailureCount
	globalMetrics.P50Latency = res.P50Latency
	globalMetrics.P95Latency = res.P95Latency
	globalMetrics.P99Latency = res.P99Latency
	globalMetrics.mu.Unlock()

	fmt.Println("--------------------------------------------------")
	fmt.Printf("Processed %d logs in: %v\n", res.TotalLogs, duration)
	fmt.Printf("Critical Failures Found: %d\n", res.FailureCount)
	fmt.Printf("Latency Profile -> p50: %.0fms | p95: %.0fms | p99: %.0fms\n",
		res.P50Latency, res.P95Latency, res.P99Latency)
	fmt.Println("--------------------------------------------------")

	persistToPostgres(res)

	fmt.Println("Engine running. Press Ctrl+C to terminate.")
	select {}
}