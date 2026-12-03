package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/store"
)

func TestStreamNewsReceivesCamelCasePayload(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "news-stream.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	hub, err := datasource.NewHub(datasource.Env{}, []string{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(Options{PasswordHash: string(hash), Crypto: job.NewCryptoSyncer(st, nil, nil, nil, 0)}, st, hub, job.NewRunner(st, hub, market.CN, time.Now()))
	h := srv.Handler()
	cookies := testAdminCookies(t, h)
	ts := httptest.NewServer(h)
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/stream?topics=news", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookies[0])
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status=%d", resp.StatusCode)
	}
	connected := make([]byte, len(": connected\n\n"))
	if _, err := io.ReadFull(resp.Body, connected); err != nil {
		t.Fatal(err)
	}
	srv.liveQuotes.PublishNews(datasource.NewsItem{ID: "n1", Title: "标题", ClusterID: "cluster-1", FirstSeen: 2, Importance: 2})
	buf := make([]byte, 4096)
	n, err := resp.Body.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	body := string(buf[:n])
	if !strings.Contains(body, `"clusterId":"cluster-1"`) || !strings.Contains(body, `"firstSeen":2`) || strings.Contains(body, `"cluster_id"`) {
		t.Fatalf("unexpected SSE payload: %s", body)
	}
}

func TestStreamLiveClosesAfterSessionDeletion(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "stream.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	hub, err := datasource.NewHub(datasource.Env{}, []string{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(Options{
		PasswordHash: string(hash),
		Crypto:       job.NewCryptoSyncer(st, nil, nil, nil, 0),
	}, st, hub, job.NewRunner(st, hub, market.CN, time.Now()))
	srv.sessionCheckInterval = 10 * time.Millisecond
	h := srv.Handler()
	cookies := testAdminCookies(t, h)
	if len(cookies) != 1 {
		t.Fatalf("login cookies = %d", len(cookies))
	}
	ts := httptest.NewServer(h)
	defer ts.Close()
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/stream?topics=alerts", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookies[0])
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", resp.StatusCode)
	}
	connected := make([]byte, len(": connected\n\n"))
	if _, err := io.ReadFull(resp.Body, connected); err != nil {
		t.Fatalf("connected event: %v", err)
	}
	if err := st.DeleteSession(context.Background(), cookies[0].Value); err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, resp.Body)
		closed <- err
	}()
	select {
	case <-closed:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("live stream remained open after session deletion")
	}
}
