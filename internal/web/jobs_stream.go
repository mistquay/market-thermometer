package web

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"
	"time"

	"market-thermometer/internal/job"
)

// v4 P18（复评 P2-6）：后台任务状态走实时推送（GET /api/stream 的 jobs 主题），不再每页每秒轮询 /api/jobs/current。
// 有人订阅时每秒看一次当前任务（进程内状态，不查库），和上次推的不一样才推 job_status，数据与 GET /api/jobs/current 相同；
// 新连上的客户端先用外壳 bootstrap（或单独请求一次）拿到当前状态。

const (
	jobsStreamTopic = "jobs"
	jobsStreamEvery = time.Second
)

type jobsStreamState struct {
	once sync.Once
}

func (s *Server) startJobsStream() {
	s.jobsStream.once.Do(func() { s.goBackground(s.jobsStreamLoop) })
}

func (s *Server) jobsStreamLoop(ctx context.Context) {
	tick := time.NewTicker(jobsStreamEvery)
	defer tick.Stop()
	var last []byte
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if !s.liveQuotes.HasSubscribers(jobsStreamTopic) {
			last = nil // 没人订阅时不比较；下一个订阅者连上后推一次当前状态
			continue
		}
		b, ok := jobStatusJSON(s.runner.Current())
		if !ok || bytes.Equal(b, last) {
			continue
		}
		last = b
		s.liveQuotes.Publish(jobsStreamTopic, job.LiveEvent{Type: "job_status", Data: json.RawMessage(b)})
	}
}

// jobStatusJSON 与 GET /api/jobs/current 的响应体一致（没有任务时是 null）。
func jobStatusJSON(v any) ([]byte, bool) {
	b, err := json.Marshal(normalizeListJSON(v))
	return b, err == nil
}
