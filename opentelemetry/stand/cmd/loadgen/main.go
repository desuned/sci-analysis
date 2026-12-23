package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

type loopConfig struct {
	RPS         float64 `yaml:"rps"`
	MaxRequests int     `yaml:"max_requests"`
}

type scenarioEntry struct {
	Name   string         `yaml:"name"`
	Count  int            `yaml:"count"`
	Params map[string]any `yaml:"params"`
}

type config struct {
	Mode       string          `yaml:"mode"`
	Rounds     int             `yaml:"rounds"`
	IntervalMS int             `yaml:"interval_ms"`
	Shuffle    bool            `yaml:"shuffle"`
	Loop       loopConfig      `yaml:"loop"`
	Scenarios  []scenarioEntry `yaml:"scenarios"`
}

type scenarioFunc func(ctx context.Context, client *http.Client, baseURL, runID string, idx int, params map[string]any) error

func buildRegistry() map[string]scenarioFunc {
	do := func(ctx context.Context, client *http.Client, url, scenario, runID string) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Scenario", scenario)
		req.Header.Set("X-Run-Id", runID)
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		_, _ = io.Copy(io.Discard, resp.Body)
		if resp.StatusCode >= 400 {
			return fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
		}
		return nil
	}

	return map[string]scenarioFunc{
		"checkout": func(ctx context.Context, c *http.Client, base, runID string, _ int, params map[string]any) error {
			u := base + "/checkout"
			if v, ok := params["async_ratio"]; ok {
				u += fmt.Sprintf("?async_ratio=%v", v)
			}
			return do(ctx, c, u, "checkout", runID)
		},
		"checkout_retry": func(ctx context.Context, c *http.Client, base, runID string, _ int, _ map[string]any) error {
			return do(ctx, c, base+"/checkout?retry=1", "checkout_retry", runID)
		},
		"checkout_cycle": func(ctx context.Context, c *http.Client, base, runID string, _ int, _ map[string]any) error {
			return do(ctx, c, base+"/checkout?cycle=1", "checkout_cycle", runID)
		},
		"self_call": func(ctx context.Context, c *http.Client, base, runID string, _ int, _ map[string]any) error {
			return do(ctx, c, base+"/self", "self_call", runID)
		},
		"noise_health": func(ctx context.Context, c *http.Client, base, runID string, _ int, _ map[string]any) error {
			return do(ctx, c, base+"/health", "noise_health", runID)
		},
		"noise_internal": func(ctx context.Context, c *http.Client, base, runID string, _ int, _ map[string]any) error {
			return do(ctx, c, base+"/noise/internal", "noise_internal", runID)
		},
		"noise_orphan": func(ctx context.Context, c *http.Client, base, runID string, _ int, _ map[string]any) error {
			return do(ctx, c, base+"/noise/orphan", "noise_orphan", runID)
		},
		"noise_no_service": func(ctx context.Context, c *http.Client, base, runID string, idx int, params map[string]any) error {
			variants := []string{"missing", "unknown_service"}
			if raw, ok := params["variants"].([]any); ok && len(raw) > 0 {
				variants = variants[:0]
				for _, item := range raw {
					variants = append(variants, fmt.Sprint(item))
				}
			}
			variant := variants[idx%len(variants)]
			return do(ctx, c, base+"/noise/no-service?variant="+variant, "noise_no_service", runID)
		},
	}
}

func loadConfig(path string, registry map[string]scenarioFunc, onlyFlag string, nFlag int) (*config, error) {
	cfg := &config{
		Mode:       "once",
		Rounds:     1,
		IntervalMS: 100,
		Loop:       loopConfig{RPS: 0.5, MaxRequests: 1000},
	}

	if data, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	if v := os.Getenv("LOAD_MODE"); v != "" {
		cfg.Mode = v
	}
	if v := os.Getenv("ROUNDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("invalid ROUNDS=%q", v)
		}
		cfg.Rounds = n
	}
	if v := os.Getenv("SCENARIOS"); v != "" {
		overrides := map[string]int{}
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			kv := strings.SplitN(part, ":", 2)
			if len(kv) != 2 {
				return nil, fmt.Errorf("invalid SCENARIOS item %q (want name:count)", part)
			}
			c, err := strconv.Atoi(strings.TrimSpace(kv[1]))
			if err != nil || c < 0 {
				return nil, fmt.Errorf("invalid count in %q", part)
			}
			overrides[strings.TrimSpace(kv[0])] = c
		}
		for i := range cfg.Scenarios {
			if c, ok := overrides[cfg.Scenarios[i].Name]; ok {
				cfg.Scenarios[i].Count = c
				delete(overrides, cfg.Scenarios[i].Name)
			}
		}
		for name, c := range overrides {
			cfg.Scenarios = append(cfg.Scenarios, scenarioEntry{Name: name, Count: c})
		}
	}

	// CLI flags take highest priority
	if onlyFlag != "" {
		count := nFlag
		if count <= 0 {
			count = 1
		}
		cfg.Mode = "once"
		cfg.Rounds = 1
		cfg.Scenarios = []scenarioEntry{{Name: onlyFlag, Count: count}}
	} else if nFlag > 0 {
		for i := range cfg.Scenarios {
			cfg.Scenarios[i].Count = nFlag
		}
	}

	if cfg.Mode != "once" && cfg.Mode != "loop" {
		return nil, fmt.Errorf("invalid mode %q (want once|loop)", cfg.Mode)
	}
	for _, s := range cfg.Scenarios {
		if _, ok := registry[s.Name]; !ok {
			return nil, fmt.Errorf("unknown scenario %q in config", s.Name)
		}
	}
	return cfg, nil
}

func main() {
	onlyFlag := flag.String("only", "", "run only a single named scenario")
	nFlag := flag.Int("n", 0, "override count (or number of runs with -only)")
	flag.Parse()

	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "/config/scenarios.yaml"
	}
	gatewayURL := os.Getenv("GATEWAY_URL")
	if gatewayURL == "" {
		gatewayURL = "http://gateway:8080"
	}
	flushWait := 3 * time.Second
	if v := os.Getenv("FLUSH_WAIT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			flushWait = d
		}
	}

	registry := buildRegistry()
	cfg, err := loadConfig(configPath, registry, *onlyFlag, *nFlag)
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := &http.Client{Timeout: 15 * time.Second}
	runID := fmt.Sprintf("run-%d", time.Now().Unix())
	counts := map[string]int{}
	errs := map[string]int{}
	seqByScenario := map[string]int{}

	log.Printf("loadgen starting (mode=%s, rounds=%d, run_id=%s, target=%s)", cfg.Mode, cfg.Rounds, runID, gatewayURL)

	execOne := func(entry scenarioEntry) {
		idx := seqByScenario[entry.Name]
		seqByScenario[entry.Name] = idx + 1
		counts[entry.Name]++
		if err := registry[entry.Name](ctx, client, gatewayURL, runID, idx, entry.Params); err != nil {
			errs[entry.Name]++
			log.Printf("scenario %s #%d error: %v", entry.Name, idx, err)
		}
	}

	if cfg.Mode == "once" {
		type item struct {
			entry scenarioEntry
		}
		var plan []item
		for r := 0; r < cfg.Rounds; r++ {
			for _, sc := range cfg.Scenarios {
				for i := 0; i < sc.Count; i++ {
					plan = append(plan, item{entry: sc})
				}
			}
		}
		if cfg.Shuffle {
			rand.Shuffle(len(plan), func(i, j int) { plan[i], plan[j] = plan[j], plan[i] })
		}
		for i, it := range plan {
			if ctx.Err() != nil {
				break
			}
			execOne(it.entry)
			if cfg.IntervalMS > 0 && i+1 < len(plan) {
				select {
				case <-ctx.Done():
				case <-time.After(time.Duration(cfg.IntervalMS) * time.Millisecond):
				}
			}
		}
	} else {
		var weighted []scenarioEntry
		for _, sc := range cfg.Scenarios {
			for i := 0; i < sc.Count; i++ {
				weighted = append(weighted, sc)
			}
		}
		if len(weighted) == 0 {
			log.Fatal("no scenarios with count > 0 for loop mode")
		}
		rps := cfg.Loop.RPS
		if rps <= 0 {
			rps = 0.5
		}
		interval := time.Duration(float64(time.Second) / rps)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		total := 0
		for ctx.Err() == nil {
			if cfg.Loop.MaxRequests > 0 && total >= cfg.Loop.MaxRequests {
				break
			}
			execOne(weighted[rand.Intn(len(weighted))])
			total++
			select {
			case <-ctx.Done():
			case <-ticker.C:
			}
		}
	}

	log.Printf("loadgen summary (run_id=%s):", runID)
	for _, sc := range cfg.Scenarios {
		if counts[sc.Name] > 0 {
			log.Printf("  %-18s executed=%d errors=%d", sc.Name, counts[sc.Name], errs[sc.Name])
		}
	}

	if flushWait > 0 && ctx.Err() == nil {
		log.Printf("waiting %s for collector batch flush...", flushWait)
		select {
		case <-ctx.Done():
		case <-time.After(flushWait):
		}
	}
	log.Println("loadgen finished.")
}
