package datasource

import (
	"net/url"
	"slices"
	"sync"
	"time"
)

type SourceHealth struct {
	Host       string    `json:"host"`
	Requests   int64     `json:"requests"`
	Successes  int64     `json:"successes"`
	Failures   int64     `json:"failures"`
	Forbidden  int64     `json:"forbidden"`
	NotImpl    int64     `json:"notImplemented"`
	LastStatus int       `json:"lastStatus"`
	LastMs     int64     `json:"lastMs"`
	LastAt     time.Time `json:"lastAt"`
}

var sourceHealth = struct {
	sync.Mutex
	items map[string]SourceHealth
}{items: map[string]SourceHealth{}}

func RecordSourceHealth(rawURL string, status int, elapsed time.Duration, failed bool) {
	host := rawURL
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Host != "" {
		host = parsed.Host
	}
	sourceHealth.Lock()
	defer sourceHealth.Unlock()
	item := sourceHealth.items[host]
	item.Host = host
	item.Requests++
	if !failed && status >= 200 && status < 300 {
		item.Successes++
	} else {
		item.Failures++
	}
	if status == 403 {
		item.Forbidden++
	}
	if status == 501 {
		item.NotImpl++
	}
	item.LastStatus = status
	item.LastMs = elapsed.Milliseconds()
	item.LastAt = time.Now()
	sourceHealth.items[host] = item
}

func SourceHealthSnapshot() []SourceHealth {
	sourceHealth.Lock()
	defer sourceHealth.Unlock()
	out := make([]SourceHealth, 0, len(sourceHealth.items))
	for _, item := range sourceHealth.items {
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b SourceHealth) int {
		if a.Host < b.Host {
			return -1
		}
		if a.Host > b.Host {
			return 1
		}
		return 0
	})
	return out
}
