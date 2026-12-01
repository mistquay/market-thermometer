package datasource

import (
	"testing"
	"time"
)

func TestSourceHealthTracksCurrentProcessRequests(t *testing.T) {
	sourceHealth.Lock()
	sourceHealth.items = map[string]SourceHealth{}
	sourceHealth.Unlock()
	RecordSourceHealth("https://example.test/data", 200, 12*time.Millisecond, false)
	RecordSourceHealth("https://example.test/data", 403, 20*time.Millisecond, true)
	items := SourceHealthSnapshot()
	if len(items) == 0 || items[0].Host != "example.test" || items[0].Requests < 2 || items[0].Successes < 1 || items[0].Forbidden < 1 {
		t.Fatalf("unexpected source health: %+v", items)
	}
}
