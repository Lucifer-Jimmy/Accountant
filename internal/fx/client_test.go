package fx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeFrankfurter serves one route shape: /v1/{date}?from=X&to=CNY.
type fakeFrankfurter struct {
	t        *testing.T
	server   *httptest.Server
	status   int
	body     string
	lastDate string
	lastFrom string
	lastTo   string
}

func newFakeFrankfurter(t *testing.T, body string) *fakeFrankfurter {
	t.Helper()
	fake := &fakeFrankfurter{t: t, status: http.StatusOK, body: body}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v1/"), "/")
		fake.lastDate = ""
		if len(parts) == 1 {
			fake.lastDate = parts[0]
		}
		fake.lastFrom = r.URL.Query().Get("from")
		fake.lastTo = r.URL.Query().Get("to")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(fake.status)
		_, _ = w.Write([]byte(fake.body))
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakeFrankfurter) provider(now time.Time) *Frankfurter {
	return NewFrankfurter().
		WithBaseURL(f.server.URL + "/v1/").
		withClock(func() time.Time { return now })
}

func TestRatesMonthThatHasEnded(t *testing.T) {
	fake := newFakeFrankfurter(t, `{"amount":1.0,"base":"USD","date":"2026-10-30","rates":{"CNY":6.6529}}`)
	provider := fake.provider(date(2026, time.November, 9))

	results := provider.Rates(context.Background(), "2026-10", []string{"USD"})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	got := results[0]
	if got.Err != nil {
		t.Fatalf("Err = %v", got.Err)
	}
	if got.Rate != "6.6529" {
		t.Fatalf("Rate = %q, want 6.6529", got.Rate)
	}
	if got.RateDate != "2026-10-30" {
		t.Fatalf("RateDate = %q, want 2026-10-30", got.RateDate)
	}
	if got.FetchedAt == "" {
		t.Fatal("FetchedAt is empty")
	}
	if fake.lastDate != "2026-10-31" {
		t.Fatalf("requested date = %q, want the month's last day 2026-10-31", fake.lastDate)
	}
	if fake.lastFrom != "USD" || fake.lastTo != "CNY" {
		t.Fatalf("requested from=%q to=%q, want USD and CNY", fake.lastFrom, fake.lastTo)
	}
}

func TestRatesCurrentMonthAsksForLatest(t *testing.T) {
	fake := newFakeFrankfurter(t, `{"amount":1.0,"base":"HKD","date":"2026-11-07","rates":{"CNY":0.9137}}`)
	provider := fake.provider(date(2026, time.November, 9))

	results := provider.Rates(context.Background(), "2026-11", []string{"HKD"})
	if results[0].Err != nil {
		t.Fatalf("Err = %v", results[0].Err)
	}
	if fake.lastDate != LatestDate {
		t.Fatalf("requested date = %q, want %q", fake.lastDate, LatestDate)
	}
}

func TestRatesKeepsSmallRateDigits(t *testing.T) {
	fake := newFakeFrankfurter(t, `{"amount":1.0,"base":"IDR","date":"2026-10-30","rates":{"CNY":0.00036857}}`)
	provider := fake.provider(date(2026, time.November, 9))

	results := provider.Rates(context.Background(), "2026-10", []string{"IDR"})
	if results[0].Err != nil {
		t.Fatalf("Err = %v", results[0].Err)
	}
	if results[0].Rate != "0.00036857" {
		t.Fatalf("Rate = %q, want 0.00036857", results[0].Rate)
	}
}

func TestRatesRejectsBadResponses(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantSub string
	}{
		{"basis currency differs", 200, `{"base":"EUR","date":"2026-10-30","rates":{"CNY":6.6}}`, "与请求不符"},
		{"date in the future", 200, `{"base":"USD","date":"2026-11-02","rates":{"CNY":6.6}}`, "晚于请求"},
		{"zero rate", 200, `{"base":"USD","date":"2026-10-30","rates":{"CNY":0}}`, "必须大于 0"},
		{"negative rate", 200, `{"base":"USD","date":"2026-10-30","rates":{"CNY":-1}}`, "必须大于 0"},
		{"no CNY", 200, `{"base":"USD","date":"2026-10-30","rates":{"EUR":0.9}}`, "没有 CNY"},
		{"not json", 200, `nonsense`, "无法解析"},
		{"no date", 200, `{"base":"USD","rates":{"CNY":6.6}}`, "没有日期"},
		{"404", 404, `{"message":"not found"}`, "不在欧洲央行"},
		{"500", 500, `oops`, "HTTP 500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeFrankfurter(t, tt.body)
			fake.status = tt.status
			provider := fake.provider(date(2026, time.November, 9))

			results := provider.Rates(context.Background(), "2026-10", []string{"USD"})
			if results[0].Err == nil {
				t.Fatalf("Err = nil, want an error containing %q", tt.wantSub)
			}
			if !strings.Contains(results[0].Err.Error(), tt.wantSub) {
				t.Fatalf("Err = %q, want it to contain %q", results[0].Err, tt.wantSub)
			}
		})
	}
}

func TestRatesOneFailureDoesNotDiscardOthers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("from") == "TWD" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"base":"USD","date":"2026-10-30","rates":{"CNY":6.6529}}`))
	}))
	defer server.Close()
	provider := NewFrankfurter().WithBaseURL(server.URL + "/v1/").withClock(func() time.Time {
		return date(2026, time.November, 9)
	})

	results := provider.Rates(context.Background(), "2026-10", []string{"USD", "TWD"})
	if results[0].Err != nil {
		t.Fatalf("USD failed: %v", results[0].Err)
	}
	if results[1].Err == nil {
		t.Fatal("TWD should have failed")
	}
}

func TestRatesFuturePeriod(t *testing.T) {
	fake := newFakeFrankfurter(t, `{}`)
	provider := fake.provider(date(2026, time.November, 9))

	results := provider.Rates(context.Background(), "2026-12", []string{"USD"})
	if results[0].Err == nil {
		t.Fatal("a future period must be an error")
	}
	if fake.lastDate != "" {
		t.Fatal("no request should have been made for a future period")
	}
}
