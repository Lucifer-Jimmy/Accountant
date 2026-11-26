package fx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// BaseURL is the Frankfurter endpoint.
const BaseURL = "https://api.frankfurter.dev/v1/"

// requestTimeout bounds one request. A month has at most a handful of
// currencies and they run concurrently, so the whole page waits about this long.
const requestTimeout = 10 * time.Second

// maxResponseBytes caps one response. Real ones are a few hundred bytes.
const maxResponseBytes = 64 << 10

// Result is one currency's fetched rate, or the reason it could not be
// fetched. Currencies are fetched concurrently, so one failure never discards
// the others; the page falls back per currency.
type Result struct {
	Currency  string // ISO 4217, never CNY
	Rate      string // CNY per one unit, the decimal string as received
	RateDate  string // the ECB date the rate belongs to, "YYYY-MM-DD"
	FetchedAt string // local time of the fetch, "2006-01-02 15:04:05"
	Err       error  // nil on success
}

// Provider fetches month-end rates. The monthly page depends only on this
// interface, so tests and offline mode substitute their own.
type Provider interface {
	// Rates returns one Result per currency, in the same order as currencies.
	Rates(ctx context.Context, period Period, currencies []string) []Result
}

// Frankfurter is the real provider: the ECB reference rates through
// api.frankfurter.dev.
type Frankfurter struct {
	http    *http.Client
	baseURL string
	now     func() time.Time
}

// NewFrankfurter returns a provider that talks to BaseURL. The client uses Go's
// default transport, so a proxy set through the HTTPS_PROXY environment
// variable still applies; the Windows system proxy setting is not read.
func NewFrankfurter() *Frankfurter {
	return &Frankfurter{
		http:    &http.Client{Timeout: requestTimeout},
		baseURL: BaseURL,
		now:     time.Now,
	}
}

// WithBaseURL points the provider at another server. Tests use a fake server;
// the app always uses BaseURL.
func (f *Frankfurter) WithBaseURL(base string) *Frankfurter {
	f.baseURL = base
	return f
}

// withClock replaces the clock, so tests can place "today" in any month.
func (f *Frankfurter) withClock(now func() time.Time) *Frankfurter {
	f.now = now
	return f
}

// Rates implements Provider. Requests run concurrently, one per currency.
func (f *Frankfurter) Rates(ctx context.Context, period Period, currencies []string) []Result {
	date, err := RequestDate(period, f.now())
	if err != nil {
		return resultsWithError(currencies, err)
	}
	results := make([]Result, len(currencies))
	var wg sync.WaitGroup
	for i, currency := range currencies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = f.rate(ctx, date, currency)
		}()
	}
	wg.Wait()
	return results
}

// rate fetches one currency. An HTTP error is reported as it is: the server
// answered, so trying another route would give the same answer.
func (f *Frankfurter) rate(ctx context.Context, date, currency string) Result {
	rate, rateDate, err := f.fetch(ctx, date, currency)
	if err != nil {
		return Result{Currency: currency, Err: err}
	}
	return Result{
		Currency:  currency,
		Rate:      rate,
		RateDate:  rateDate,
		FetchedAt: f.now().Format(localTimeLayout),
	}
}

// fetch performs one request and validates the response: base equals the
// currency, the date is not after the requested one, and the rate is positive.
func (f *Frankfurter) fetch(ctx context.Context, date, currency string) (rate, rateDate string, err error) {
	query := url.Values{"from": {currency}, "to": {"CNY"}}
	endpoint := f.baseURL + url.PathEscape(date) + "?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", fmt.Errorf("无法构造汇率请求：%w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := f.http.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("无法获取 %s 的汇率：%w", currency, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", "", fmt.Errorf("无法读取 %s 的汇率：%w", currency, err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", &HTTPError{Currency: currency, Status: resp.StatusCode, Body: string(body)}
	}

	var payload struct {
		Base  string                     `json:"base"`
		Date  string                     `json:"date"`
		Rates map[string]json.RawMessage `json:"rates"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return "", "", fmt.Errorf("%s 的汇率响应无法解析：%w", currency, err)
	}
	if payload.Base != currency {
		return "", "", fmt.Errorf("%s 的汇率响应来自 %q，与请求不符", currency, payload.Base)
	}
	rateDate, err = validateRateDate(payload.Date, date)
	if err != nil {
		return "", "", err
	}
	raw, ok := payload.Rates["CNY"]
	if !ok {
		return "", "", fmt.Errorf("%s 的汇率响应中没有 CNY", currency)
	}
	number, ok := jsonNumber(raw)
	if !ok {
		return "", "", fmt.Errorf("%s 的汇率不是数字", currency)
	}
	if err := validateRate(number); err != nil {
		return "", "", err
	}
	return number, rateDate, nil
}

// HTTPError reports a non-200 answer, for example 404 for a currency the ECB
// does not publish (TWD, MOP) or for a future date.
type HTTPError struct {
	Currency string
	Status   int
	Body     string
}

func (e *HTTPError) Error() string {
	if e.Status == http.StatusNotFound {
		return fmt.Sprintf("%s 不在欧洲央行的汇率列表中，请手动输入汇率", e.Currency)
	}
	return fmt.Sprintf("获取 %s 的汇率失败：HTTP %d", e.Currency, e.Status)
}

func resultsWithError(currencies []string, err error) []Result {
	results := make([]Result, len(currencies))
	for i, currency := range currencies {
		results[i] = Result{Currency: currency, Err: err}
	}
	return results
}
