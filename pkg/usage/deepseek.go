package usage

import (
	"context"
	"encoding/json"
	"gopkg.in/yaml.v3"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// DeepSeek reports monetary credit, not rolling subscription percentages.
type DeepSeek struct{}

func (DeepSeek) Name() string { return "DeepSeek" }
func (DeepSeek) Capture(ctx context.Context) (Quota, error) {
	key := strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	endpoint, header := "https://api.deepseek.com/user/balance", "Authorization"
	harness := key == ""
	if harness {
		home, _ := os.UserHomeDir()
		dir := os.Getenv("DSH_HOME")
		if dir == "" {
			dir = filepath.Join(home, ".dsh")
		}
		data, err := os.ReadFile(filepath.Join(dir, ".credentials.yaml"))
		if err != nil {
			return Quota{}, ErrUnavailable
		}
		key = deepSeekHarnessToken(data)
		if key == "" {
			return Quota{}, ErrUnavailable
		}
		endpoint, header = "https://platform.deepseek.com/api/v0/users/get_user_summary", "x-dsh-auth-token"
	} else {
		key = "Bearer " + key
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Quota{}, ErrUnavailable
	}
	req.Header.Set(header, key)
	req.Header.Set("Accept", "application/json")
	// Never forward an account grant or API key through a redirect.
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return Quota{}, ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Quota{}, ErrUnavailable
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return Quota{}, ErrUnavailable
	}
	if harness {
		return parseDeepSeekHarness(data)
	}
	return parseDeepSeek(data)
}

// Read only the existing official Harness grant, bound to its original issuer.
// Parse errors are deliberately sanitized: YAML errors can quote secret values.
func deepSeekHarnessToken(data []byte) string {
	if len(data) > 1<<20 {
		return ""
	}
	var doc struct {
		Version int `yaml:"version"`
		Records map[string]struct {
			Kind    string `yaml:"kind"`
			Payload struct {
				Version int    `yaml:"version"`
				Token   string `yaml:"token"`
				Issuer  string `yaml:"issuer"`
			} `yaml:"payload"`
		} `yaml:"records"`
	}
	if yaml.Unmarshal(data, &doc) != nil || doc.Version != 1 {
		return ""
	}
	r := doc.Records["deepseek-account-platform/default"]
	if r.Kind != "grant" || r.Payload.Version != 1 || r.Payload.Issuer != "https://platform.deepseek.com" {
		return ""
	}
	return r.Payload.Token
}

var balanceDecimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]{1,3})?$`)

func validBalance(currency, amount string) bool {
	if currency != "USD" && currency != "CNY" || len(amount) == 0 || len(amount) > 100 {
		return false
	}
	// Bound the decimal exponent before allocating an exact rational.
	if !balanceDecimal.MatchString(amount) {
		return false
	}
	_, ok := new(big.Rat).SetString(amount)
	return ok
}
func parseDeepSeek(data []byte) (Quota, error) {
	var response struct {
		Balances []struct {
			Currency string `json:"currency"`
			Total    string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	if json.Unmarshal(data, &response) != nil || len(response.Balances) == 0 {
		return Quota{}, ErrUnavailable
	}
	q := Quota{}
	for _, b := range response.Balances {
		if !validBalance(b.Currency, b.Total) {
			return Quota{}, ErrUnavailable
		}
		q.Balances = append(q.Balances, Balance{Currency: b.Currency, Amount: b.Total})
	}
	return q, nil
}
func parseDeepSeekHarness(data []byte) (Quota, error) {
	type wallet struct {
		Currency string `json:"currency"`
		Balance  string `json:"balance"`
	}
	var response struct {
		Code *int `json:"code"`
		Data struct {
			Code    *int `json:"biz_code"`
			Wallets struct {
				Normal []wallet `json:"normal_wallets"`
				Bonus  []wallet `json:"bonus_wallets"`
			} `json:"biz_data"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &response) != nil || response.Code == nil || *response.Code != 0 || response.Data.Code == nil || *response.Data.Code != 0 {
		return Quota{}, ErrUnavailable
	}
	totals := map[string]*big.Rat{}
	for _, w := range append(response.Data.Wallets.Normal, response.Data.Wallets.Bonus...) {
		if !validBalance(w.Currency, w.Balance) {
			return Quota{}, ErrUnavailable
		}
		n, _ := new(big.Rat).SetString(w.Balance)
		if totals[w.Currency] == nil {
			totals[w.Currency] = new(big.Rat)
		}
		totals[w.Currency].Add(totals[w.Currency], n)
	}
	q := Quota{}
	for _, currency := range []string{"USD", "CNY"} {
		if n := totals[currency]; n != nil {
			amount := strings.TrimRight(strings.TrimRight(n.FloatString(8), "0"), ".")
			q.Balances = append(q.Balances, Balance{Currency: currency, Amount: amount})
		}
	}
	if len(q.Balances) == 0 {
		return q, ErrUnavailable
	}
	return q, nil
}
