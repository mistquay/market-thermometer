package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
)

func postStreamTopics(t *testing.T, ts *httptest.Server, cookie *http.Cookie, id string, topics ...string) int {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"id": id, "topics": topics})
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/stream/topics", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", ts.URL)
	req.AddCookie(cookie)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// v4 P1：mux 连接先推 hello（连接 id），之后可以在连接内增减主题，不必断开重连。
func TestStreamTopicsUpdateWithoutReconnect(t *testing.T) {
	srv, h := newStreamTestServer(t)
	cookies := testAdminCookies(t, h)
	ts := httptest.NewServer(h)
	defer ts.Close()
	code, frames, hello, closeStream := openStreamHello(t, ts, cookies[0], "topics=alerts&mux=1")
	defer closeStream()
	if code != http.StatusOK {
		t.Fatalf("stream status=%d", code)
	}
	var id string
	select {
	case raw := <-hello:
		var env struct {
			Topic string `json:"topic"`
			Data  struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(raw), &env); err != nil || env.Topic != "" || len(env.Data.ID) < 32 {
			t.Fatalf("hello frame %q: %v", raw, err)
		}
		id = env.Data.ID
	case <-time.After(3 * time.Second):
		t.Fatal("mux stream must send a hello frame with its connection id")
	}
	next := func() string {
		t.Helper()
		select {
		case frame, ok := <-frames:
			if !ok {
				t.Fatal("stream closed")
			}
			var env struct {
				Topic string `json:"topic"`
			}
			_ = json.Unmarshal([]byte(frame.data), &env)
			return frame.event + "@" + env.Topic
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for frame")
		}
		return ""
	}

	// 加上 news 与 pm：同一条连接收到新闻与 pm 汇总
	if code := postStreamTopics(t, ts, cookies[0], id, "alerts", "news", "pm"); code != http.StatusOK {
		t.Fatalf("add topics: %d", code)
	}
	if got := next(); got != "tick@pm" {
		t.Fatalf("adding pm must push a tick right away, got %s", got)
	}
	srv.liveQuotes.PublishNews(datasource.NewsItem{ID: "n1", Title: "快讯", FirstSeen: 1, Importance: 1})
	for got := next(); got != "news@news"; got = next() {
		if got != "tick@pm" {
			t.Fatalf("unexpected frame %s", got)
		}
	}

	// 去掉 alerts 与 pm：alerts 事件不再推送，news 照常
	if code := postStreamTopics(t, ts, cookies[0], id, "news"); code != http.StatusOK {
		t.Fatalf("remove topics: %d", code)
	}
	srv.liveQuotes.Publish("alerts", job.LiveEvent{Type: "alert_triggered", Data: map[string]any{"id": 1}})
	srv.liveQuotes.PublishNews(datasource.NewsItem{ID: "n2", Title: "快讯二", FirstSeen: 2, Importance: 1})
	for got := next(); got != "news@news"; got = next() {
		if got != "tick@pm" { // 退订前已在路上的 pm 汇总可以容忍
			t.Fatalf("removed topic still delivered: %s", got)
		}
	}

	// 无效主题、未知连接、别的会话都不能改订阅
	if code := postStreamTopics(t, ts, cookies[0], id, "bogus"); code != http.StatusBadRequest {
		t.Fatalf("invalid topic: %d", code)
	}
	if code := postStreamTopics(t, ts, cookies[0], "no-such-id", "news"); code != http.StatusNotFound {
		t.Fatalf("unknown id: %d", code)
	}
	other := testAdminCookies(t, h)
	if code := postStreamTopics(t, ts, other[0], id, "news"); code != http.StatusNotFound {
		t.Fatalf("another session must not touch this connection: %d", code)
	}

	// 连接断开后 id 作废
	closeStream()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, ok := srv.streamConns.Load(id); !ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("closed stream must be unregistered")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if code := postStreamTopics(t, ts, cookies[0], id, "news"); code != http.StatusNotFound {
		t.Fatalf("closed connection: %d", code)
	}
}

// 旧模式（不带 mux=1）不推 hello、不登记连接。
func TestLegacyStreamHasNoHello(t *testing.T) {
	srv, h := newStreamTestServer(t)
	cookies := testAdminCookies(t, h)
	ts := httptest.NewServer(h)
	defer ts.Close()
	code, _, hello, closeStream := openStreamHello(t, ts, cookies[0], "topics=news,alerts")
	defer closeStream()
	if code != http.StatusOK {
		t.Fatalf("legacy stream: %d", code)
	}
	select {
	case raw := <-hello:
		t.Fatalf("legacy stream must not send hello: %s", raw)
	case <-time.After(300 * time.Millisecond):
	}
	count := 0
	srv.streamConns.Range(func(any, any) bool { count++; return true })
	if count != 0 {
		t.Fatalf("legacy stream registered %d connections", count)
	}
}
