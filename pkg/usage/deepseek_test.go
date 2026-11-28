package usage

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDeepSeekBalances(t *testing.T) {
	q, err := parseDeepSeek([]byte(`{"is_available":false,"balance_infos":[{"currency":"USD","total_balance":"0.00"}]}`))
	if err != nil || len(q.Balances) != 1 || q.Balances[0].Amount != "0.00" || q.FiveHour.Available || q.Weekly.Available {
		t.Fatalf("zero balance: %+v %v", q, err)
	}
	for _, s := range []string{`{}`, `{"balance_infos":[{"currency":"USD","total_balance":"NaN"}]}`, `{"balance_infos":[{"currency":"BTC","total_balance":"1"}]}`} {
		if _, err := parseDeepSeek([]byte(s)); err == nil {
			t.Fatal("accepted invalid balance")
		}
	}
	q, err = parseDeepSeekHarness([]byte(`{"code":0,"data":{"biz_code":0,"biz_data":{"normal_wallets":[{"currency":"USD","balance":"1.10"},{"currency":"CNY","balance":"0E-16"}],"bonus_wallets":[{"currency":"USD","balance":"0.2"}]}}}`))
	if err != nil || len(q.Balances) != 2 || q.Balances[0].Amount != "1.3" || q.Balances[1].Amount != "0" {
		t.Fatalf("wallet totals: %+v %v", q, err)
	}
	for _, s := range []string{`{}`, `{"code":40003}`, `{"code":0,"data":{"biz_code":0,"biz_data":{}}}`} {
		if _, err := parseDeepSeekHarness([]byte(s)); err == nil {
			t.Fatal("unavailable is not zero")
		}
	}
	q.CapturedAt = time.Now().Add(-11 * time.Minute)
	if len(q.Visible(time.Now()).Balances) != 0 {
		t.Fatal("stale balance shown")
	}
}
func TestDeepSeekHarnessGrantBoundToIssuer(t *testing.T) {
	fixture := "version: 1\nrecords:\n  deepseek-account-platform/default:\n    kind: grant\n    payload:\n      version: 1\n      token: test-secret\n      issuer: https://platform.deepseek.com\n"
	if deepSeekHarnessToken([]byte(fixture)) != "test-secret" {
		t.Fatal("grant not recognized")
	}
	for _, s := range []string{strings.ReplaceAll(fixture, "https://platform.deepseek.com", "https://other.example"), strings.ReplaceAll(fixture, "version: 1", "version: 2"), "invalid: [test-secret"} {
		if deepSeekHarnessToken([]byte(s)) != "" {
			t.Fatal("accepted invalid or foreign grant")
		}
	}
}

type deepSeekTransport func(*http.Request) (*http.Response, error)

func (f deepSeekTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDeepSeekCaptureUsesOfficialAPI(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "test-key")
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = deepSeekTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.String() != "https://api.deepseek.com/user/balance" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("wrong balance request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"balance_infos":[{"currency":"USD","total_balance":"2.25"}]}`))}, nil
	})
	q, err := (DeepSeek{}).Capture(context.Background())
	if err != nil || len(q.Balances) != 1 {
		t.Fatalf("capture failed: %v", err)
	}
}
