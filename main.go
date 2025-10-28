package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Port              int
	Target            string
	MinDelay          int     // milliseconds
	MaxDelay          int     // milliseconds
	ErrorRate         float64 // 0.0 to 1.0
	OutageRate        float64 // 0.0 to 1.0 (probability per minute)
	MinOutageDuration int     // seconds
	MaxOutageDuration int     // seconds
	PathPatterns      string  // comma-separated regex patterns
	compiledPatterns  []*regexp.Regexp
}

type ProxyState struct {
	mu              sync.RWMutex
	inOutage        bool
	outageEndsAt    time.Time
	lastOutageCheck time.Time
}

var (
	config Config
	state  ProxyState
)

func init() {
	flag.IntVar(&config.Port, "port", 8080, "Proxy port")
	flag.StringVar(&config.Target, "target", "http://localhost:3000", "Target server URL")
	flag.IntVar(&config.MinDelay, "min-delay", 10, "Minimum delay in milliseconds")
	flag.IntVar(&config.MaxDelay, "max-delay", 500, "Maximum delay in milliseconds")
	flag.Float64Var(&config.ErrorRate, "error-rate", 0.05, "Random error rate (0.0-1.0)")
	flag.Float64Var(&config.OutageRate, "outage-rate", 0.1, "Outage probability per minute (0.0-1.0)")
	flag.IntVar(&config.MinOutageDuration, "min-outage", 5, "Minimum outage duration in seconds")
	flag.IntVar(&config.MaxOutageDuration, "max-outage", 30, "Maximum outage duration in seconds")
	flag.StringVar(&config.PathPatterns, "patterns", "", "Comma-separated regex patterns to match paths (empty = match all)")
}

func main() {
	flag.Parse()

	targetURL, err := url.Parse(config.Target)
	if err != nil {
		log.Fatalf("Invalid target URL: %v", err)
	}

	// Compile regex patterns if provided
	if config.PathPatterns != "" {
		patterns := strings.Split(config.PathPatterns, ",")
		for _, pattern := range patterns {
			pattern = strings.TrimSpace(pattern)
			if pattern == "" {
				continue
			}
			re, err := regexp.Compile(pattern)
			if err != nil {
				log.Fatalf("Invalid regex pattern '%s': %v", pattern, err)
			}
			config.compiledPatterns = append(config.compiledPatterns, re)
		}
		log.Printf("Loaded %d path patterns", len(config.compiledPatterns))
	}

	state.lastOutageCheck = time.Now()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		proxyHandler(w, r, targetURL)
	})

	log.Printf("Starting mayhem proxy on port %d", config.Port)
	log.Printf("Target: %s", config.Target)
	log.Printf("Delay range: %d-%dms", config.MinDelay, config.MaxDelay)
	log.Printf("Error rate: %.2f%%", config.ErrorRate*100)
	log.Printf("Outage rate: %.2f/min, duration: %d-%ds", config.OutageRate, config.MinOutageDuration, config.MaxOutageDuration)
	if len(config.compiledPatterns) > 0 {
		log.Printf("Mayhem applies only to paths matching patterns")
	} else {
		log.Printf("Mayhem applies to all paths")
	}

	if err := http.ListenAndServe(fmt.Sprintf(":%d", config.Port), nil); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func proxyHandler(w http.ResponseWriter, r *http.Request, targetURL *url.URL) {
	// Check if mayhem should apply to this path
	shouldApplyMayhem := len(config.compiledPatterns) == 0 // If no patterns, apply to all
	if !shouldApplyMayhem {
		path := r.URL.Path
		for _, pattern := range config.compiledPatterns {
			if pattern.MatchString(path) {
				shouldApplyMayhem = true
				break
			}
		}
	}

	// Apply mayhem effects only if the path matches
	if shouldApplyMayhem {
		// Check for outages
		checkOutage()

		// Simulate delay
		delay := time.Duration(config.MinDelay+rand.Intn(config.MaxDelay-config.MinDelay+1)) * time.Millisecond
		time.Sleep(delay)

		// Check if in outage
		state.mu.RLock()
		inOutage := state.inOutage
		outageEndsAt := state.outageEndsAt
		state.mu.RUnlock()

		if inOutage {
			log.Printf("[OUTAGE] %s %s - 503 (outage until %s)", r.Method, r.URL.Path, outageEndsAt.Format("15:04:05"))
			http.Error(w, "Service Unavailable - System Outage", http.StatusServiceUnavailable)
			return
		}

		// Random errors
		if rand.Float64() < config.ErrorRate {
			statusCode := http.StatusInternalServerError
			if rand.Float64() < 0.6 { // 60% 503, 40% 500
				statusCode = http.StatusServiceUnavailable
			}
			log.Printf("[ERROR] %s %s - %d (simulated)", r.Method, r.URL.Path, statusCode)
			http.Error(w, fmt.Sprintf("Simulated Error: %d", statusCode), statusCode)
			return
		}
	}

	// Build proxy request
	proxyURL := *targetURL
	proxyURL.Path = r.URL.Path
	proxyURL.RawQuery = r.URL.RawQuery

	proxyReq, err := http.NewRequest(r.Method, proxyURL.String(), r.Body)
	if err != nil {
		log.Printf("[ERROR] Failed to create proxy request: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	// Copy headers
	for key, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	// Execute request
	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(proxyReq)
	if err != nil {
		log.Printf("[ERROR] %s %s - proxy request failed: %v", r.Method, r.URL.Path, err)
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
		return
	}
	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			log.Printf("[ERROR] Failed to close response body: %v", err)
		}
	}(resp.Body)

	// Copy response headers
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// Copy status code and body
	w.WriteHeader(resp.StatusCode)
	_, err = io.Copy(w, resp.Body)
	if err != nil {
		return
	}

	if shouldApplyMayhem {
		delay := time.Duration(config.MinDelay+rand.Intn(config.MaxDelay-config.MinDelay+1)) * time.Millisecond
		log.Printf("[OK] %s %s - %d (delay: %dms)", r.Method, r.URL.Path, resp.StatusCode, delay.Milliseconds())
	} else {
		log.Printf("[PASS] %s %s - %d (no mayhem)", r.Method, r.URL.Path, resp.StatusCode)
	}
}

func checkOutage() {
	state.mu.Lock()
	defer state.mu.Unlock()

	now := time.Now()

	// If currently in outage, check if it's over
	if state.inOutage {
		if now.After(state.outageEndsAt) {
			state.inOutage = false
			log.Printf("[OUTAGE] Outage ended")
		}
		return
	}

	// Check if we should start a new outage
	timeSinceCheck := now.Sub(state.lastOutageCheck).Minutes()
	state.lastOutageCheck = now

	// Probability of outage starting in this time window
	outageProb := config.OutageRate * timeSinceCheck
	if rand.Float64() < outageProb {
		duration := time.Duration(config.MinOutageDuration+rand.Intn(config.MaxOutageDuration-config.MinOutageDuration+1)) * time.Second
		state.inOutage = true
		state.outageEndsAt = now.Add(duration)
		log.Printf("[OUTAGE] Starting outage for %s (until %s)", duration, state.outageEndsAt.Format("15:04:05"))
	}
}
