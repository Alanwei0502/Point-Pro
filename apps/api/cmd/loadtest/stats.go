package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// kind 是請求的種類，分開統計才看得出哪裡變慢。
type kind string

const (
	kindGuestPage  kind = "顧客點餐頁"
	kindDevicePage kind = "門市裝置的畫面"
	kindReachable  kind = "確認連線"
	kindRead       kind = "API 讀取"
	kindWrite      kind = "API 寫入"
	kindLive       kind = "即時更新"
)

var kinds = []kind{kindGuestPage, kindDevicePage, kindReachable, kindRead, kindWrite, kindLive}

type stats struct {
	mu       sync.Mutex
	times    map[kind][]time.Duration
	failures map[kind]map[string]int
}

func newStats() *stats {
	s := &stats{}
	s.reset()
	return s
}

func (s *stats) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.times, s.failures = map[kind][]time.Duration{}, map[kind]map[string]int{}
}

func (s *stats) add(k kind, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.times[k] = append(s.times[k], d)
}

func (s *stats) fail(k kind, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failures[k] == nil {
		s.failures[k] = map[string]int{}
	}
	s.failures[k][reason]++
}

type report []row

type row struct {
	kind          kind
	count, failed int
	reasons       map[string]int
	p50, p95, max time.Duration
}

func (s *stats) report() (r report) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range kinds {
		times := slices.Sorted(slices.Values(s.times[k]))
		line := row{kind: k, count: len(times), reasons: s.failures[k]}
		for _, n := range line.reasons {
			line.failed += n
		}
		if len(times) > 0 {
			line.p50, line.p95, line.max = times[len(times)/2], times[len(times)*95/100], times[len(times)-1]
		}
		if line.count+line.failed > 0 {
			r = append(r, line)
		}
	}
	return r
}

func (r report) healthy() bool {
	return !slices.ContainsFunc(r, func(l row) bool {
		return l.p95 > slowPage || float64(l.failed) > tooManyFailures*float64(l.count+l.failed)
	})
}

func (r report) table(d time.Duration) string {
	var b strings.Builder
	b.WriteString("| 請求 | 每秒 | 一般（p50） | 95% 以內 | 最慢 | 失敗 |\n|---|---|---|---|---|---|\n")
	for _, l := range r {
		failed := fmt.Sprint(l.failed)
		if l.failed > 0 {
			failed += fmt.Sprintf(" %v", l.reasons)
		}
		fmt.Fprintf(&b, "| %s | %.1f | %d ms | %d ms | %d ms | %s |\n", l.kind, float64(l.count)/d.Seconds(),
			l.p50.Milliseconds(), l.p95.Milliseconds(), l.max.Milliseconds(), failed)
	}
	return b.String()
}

// watchContainers 等 d 這麼久，期間記錄每個容器使用的 CPU 與記憶體。
func watchContainers(ctx context.Context, d time.Duration) (string, error) {
	const samples = 4
	usage := map[string][]string{}
	end := time.Now().Add(d)
	for n := range samples {
		if err := sleep(ctx, time.Until(end.Add(-d*time.Duration(samples-1-n)/samples-2*time.Second))); err != nil {
			return "", err
		}
		out, err := exec.CommandContext(ctx, "docker", "stats", "--no-stream", "--format", "{{json .}}").Output()
		if err != nil {
			return "", fmt.Errorf("讀取容器用量失敗：%w", err)
		}
		for line := range strings.Lines(string(out)) {
			var c struct{ Name, CPUPerc, MemUsage string }
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				return "", fmt.Errorf("讀取容器用量失敗：%w", err)
			}
			memory, _, _ := strings.Cut(c.MemUsage, " / ")
			usage[c.Name] = append(usage[c.Name], c.CPUPerc+" "+memory)
		}
	}
	if err := sleep(ctx, time.Until(end)); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("| 容器 | CPU（100% 是一個核心）與記憶體 |\n|---|---|\n")
	for _, name := range []string{"web", "api", "caddy", "db"} {
		for container, values := range usage {
			if strings.HasSuffix(container, "-"+name+"-1") {
				fmt.Fprintf(&b, "| %s | %s |\n", name, strings.Join(values, "、"))
			}
		}
	}
	return b.String(), nil
}
