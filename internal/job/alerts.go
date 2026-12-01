package job

import (
	"context"
	"errors"
	"log"
	"math"
	"slices"
	"sync"
	"time"

	"market-thermometer/internal/datasource"
	"market-thermometer/internal/indicator"
	"market-thermometer/internal/notify"
	"market-thermometer/internal/portfolio"
	"market-thermometer/internal/store"
)

type AlertEngine struct {
	store    *store.Store
	hub      *LiveQuoteHub
	now      func() time.Time
	reload   chan struct{}
	dates    chan string
	delivery chan store.PriceAlertLog
	send     func(context.Context, notify.Message)
}

func NewAlertEngine(st *store.Store, hub *LiveQuoteHub, pusher *Pusher, now func() time.Time) *AlertEngine {
	return &AlertEngine{store: st, hub: hub, now: now, reload: make(chan struct{}, 1), dates: make(chan string, 1),
		delivery: make(chan store.PriceAlertLog, 64), send: func(ctx context.Context, msg notify.Message) {
			if pusher == nil {
				return
			}
			channels, err := pusher.enabledChannels(ctx)
			if err != nil {
				log.Printf("盯盘告警读取通知渠道: %v", err)
				return
			}
			for _, result := range pusher.SendTo(ctx, channels, msg) {
				if result.Error != "" {
					log.Printf("盯盘告警发送失败，渠道 ID %d", result.ID)
				}
			}
		}}
}

func (e *AlertEngine) Reload() {
	select {
	case e.reload <- struct{}{}:
	default:
	}
}

func (e *AlertEngine) QueueDaily(date string) {
	select {
	case e.dates <- date:
	default:
	}
}

func (e *AlertEngine) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	wg.Go(func() {
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case entry := <-e.delivery:
				pushCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				e.send(pushCtx, notify.Message{Title: "盯盘告警", Lines: []string{entry.Message}})
				cancel()
			}
		}
	})
	wg.Go(func() {
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case day := <-e.dates:
				dailyCtx, cancel := context.WithTimeout(ctx, time.Minute)
				if err := e.EvaluateDaily(dailyCtx, day); err != nil && ctx.Err() == nil {
					log.Printf("盯盘告警收盘评估 %s: %v", day, err)
				}
				cancel()
			}
		}
	})

	type subscription struct {
		cancel context.CancelFunc
		alerts []store.PriceAlert
	}
	subs := map[string]subscription{}
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		alerts, err := e.store.PriceAlerts(ctx, true)
		if err == nil {
			desired := e.alertTopics(alerts)
			for topic, current := range subs {
				if len(desired[topic]) == 0 {
					current.cancel()
					delete(subs, topic)
				}
			}
			for topic, rules := range desired {
				old := subs[topic]
				if slices.Equal(old.alerts, rules) {
					continue
				}
				// Register the new listener before releasing the old one to keep the shared poller alive.
				events, release := e.hub.Subscribe(topic)
				watchCtx, stop := context.WithCancel(ctx)
				subs[topic] = subscription{cancel: func() { stop(); release() }, alerts: rules}
				if old.cancel != nil {
					old.cancel()
				}
				wg.Go(func() {
					defer release()
					e.watch(watchCtx, rules, events)
				})
			}
		} else if ctx.Err() == nil {
			log.Printf("盯盘告警读取规则: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		case <-e.reload:
		}
	}
}

func (e *AlertEngine) alertTopics(alerts []store.PriceAlert) map[string][]store.PriceAlert {
	topics := map[string][]store.PriceAlert{}
	cryptoSymbols := e.hub.crypto.Symbols()
	trading := e.hub.trading()
	for _, a := range alerts {
		if a.Metric != "price" && a.Metric != "change_pct" {
			continue
		}
		a.LastTriggeredAt = 0 // Delivery updates do not change a subscription.
		if a.Kind == "crypto" {
			if e.hub.crypto.Configured() && slices.Contains(cryptoSymbols, a.Code) {
				topic := "crypto:" + a.Code
				topics[topic] = append(topics[topic], a)
			}
		} else if trading {
			topic := "quote:" + a.Kind + ":" + a.Code
			topics[topic] = append(topics[topic], a)
		}
	}
	return topics
}

// The existing CN quote payload exposes its price and percentage without coupling jobs to HTTP types.
type alertQuote interface {
	AlertSample() (price, change float64, at time.Time, valid bool)
}

func (e *AlertEngine) watch(ctx context.Context, rules []store.PriceAlert, events <-chan LiveEvent) {
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			var price float64
			var change *float64
			var at time.Time
			switch quote := event.Data.(type) {
			case CryptoTick:
				price, change, at = quote.Price, quote.Pct24h, quote.Time
			case alertQuote:
				if !e.hub.trading() {
					continue
				}
				p, c, when, valid := quote.AlertSample()
				if !valid {
					continue
				}
				price, change, at = p, &c, when
			}
			now := e.now()
			if price <= 0 || at.IsZero() || now.Sub(at) > 2*time.Minute || at.Sub(now) > time.Minute {
				continue
			}
			for _, rule := range rules {
				value := price
				if rule.Metric == "change_pct" {
					if change == nil || math.IsNaN(*change) {
						continue
					}
					value = *change
				}
				if err := e.observe(ctx, rule, value, at, now); err != nil && ctx.Err() == nil {
					log.Printf("盯盘告警 %d: %v", rule.ID, err)
				}
			}
		}
	}
}

func (e *AlertEngine) observe(ctx context.Context, rule store.PriceAlert, value float64, at, now time.Time) error {
	entry, err := e.store.ObservePriceAlert(ctx, rule, value, at, now)
	if err != nil || entry == nil {
		return err
	}
	e.hub.publish("alerts", nil, LiveEvent{Type: "alert_triggered", Data: *entry}, "")
	select {
	case e.delivery <- *entry:
	case <-ctx.Done():
	}
	return nil
}

func (e *AlertEngine) EvaluateDaily(ctx context.Context, day string) error {
	date, err := time.ParseInLocation(time.DateOnly, day, datasource.Shanghai)
	if err != nil {
		return err
	}
	alerts, err := e.store.PriceAlerts(ctx, true)
	if err != nil {
		return err
	}
	type reading struct {
		value *float64
		err   error
	}
	readings := map[[3]string]reading{}
	var failures []error
	for _, a := range alerts {
		if a.Metric != "pe_pct" && a.Metric != "rsi14" {
			continue
		}
		key := [3]string{a.Kind, a.Code, a.Metric}
		data, ok := readings[key]
		if !ok {
			if a.Metric == "pe_pct" {
				data.value, data.err = e.store.StockPEPercentile(ctx, a.Code, date)
			} else {
				data.value, data.err = e.dailyRSI(ctx, a, date)
			}
			readings[key] = data
			failures = append(failures, data.err)
		}
		if data.value != nil {
			failures = append(failures, e.observe(ctx, a, *data.value, date, e.now()))
		}
	}
	return errors.Join(failures...)
}

func (e *AlertEngine) dailyRSI(ctx context.Context, a store.PriceAlert, date time.Time) (*float64, error) {
	var closes []float64
	if a.Kind == "crypto" {
		// Daily crypto candles use UTC and must have closed by the evaluation time.
		end := date.Add(12 * time.Hour).UTC().Truncate(24 * time.Hour).UnixMilli()
		bars, err := e.store.KlinesBefore(ctx, a.Code, "1d", end, 250)
		if err != nil || len(bars) == 0 || bars[len(bars)-1].T != end-24*time.Hour.Milliseconds() {
			return nil, err
		}
		for _, b := range bars {
			closes = append(closes, b.Close)
		}
	} else {
		bars, err := e.store.StockBars(ctx, a.Code, date.AddDate(-1, 0, 0).Format(time.DateOnly))
		if err != nil {
			return nil, err
		}
		day := date.Format(time.DateOnly)
		var dates []string
		var raw, mults []float64
		for _, b := range bars {
			if b.Date > day {
				break
			}
			dates, raw, mults = append(dates, b.Date), append(raw, b.Close), append(mults, b.Mult)
		}
		if len(dates) == 0 || dates[len(dates)-1] != day {
			return nil, nil
		}
		adjusted := portfolio.HFQ(dates, raw, mults)
		for _, d := range dates {
			closes = append(closes, adjusted[d])
		}
	}
	if len(closes) < 15 {
		return nil, nil
	}
	rsi := indicator.RSI(closes, 14)
	return &rsi[len(rsi)-1], nil
}
