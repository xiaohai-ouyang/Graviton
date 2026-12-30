package telecom

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"graviton/internal/storage"
)

// All three login protocols use base64 SPKI keys and PKCS#1 v1.5 fields.
func encryptLoginField(publicKey, plain string) (string, error) {
	der, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil {
		return "", ErrProtocolError
	}
	key, err := x509.ParsePKIXPublicKey(der)
	pub, ok := key.(*rsa.PublicKey)
	if err != nil || !ok {
		return "", ErrProtocolError
	}
	encrypted, err := rsa.EncryptPKCS1v15(rand.Reader, pub, []byte(plain))
	if err != nil {
		return "", ErrProtocolError
	}
	return base64.StdEncoding.EncodeToString(encrypted), nil
}

// No redirects on queries. A carrier may redirect an expired session to a login page.
func newCarrierClient() *http.Client {
	return &http.Client{
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var errHTTPRateLimit = fmt.Errorf("%w: HTTP 429", ErrCarrierRejected)

// Only return known errors. URLs, cookies and upstream error pages may contain secrets.
func carrierResponse(client *http.Client, req *http.Request) ([]byte, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, ErrCannotConnect
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, errHTTPRateLimit
	case resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode >= 300 && resp.StatusCode < 400:
		return nil, ErrAuthExpired
	case resp.StatusCode >= 500:
		return nil, ErrCannotConnect
	case resp.StatusCode != 200:
		return nil, ErrCarrierRejected
	}

	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, ErrCannotConnect
	}
	if len(raw) > limit {
		return nil, ErrProtocolError
	}
	return raw, nil // The mobile login form also uses this for binary CAPTCHA images.
}

func queryJSON(client *http.Client, req *http.Request) (map[string]any, error) {
	raw, err := carrierResponse(client, req)
	if err != nil {
		return nil, err
	}
	return parseCarrierJSON(bytes.TrimSpace(raw))
}

func parseCarrierJSON(raw []byte) (map[string]any, error) {
	var payload any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return nil, ErrProtocolError
	}
	if m := object(payload); m != nil {
		return m, nil
	}
	// Unicom sometimes returns a bare error code instead of the normal envelope.
	switch anyToString(payload) {
	case "999999", "999998":
		return nil, ErrAuthExpired
	}
	return nil, ErrProtocolError
}

func checkSessionPhone(phone, received string) error {
	got := strings.TrimPrefix(sanitizePhone(received), "+86")
	if len(got) != len(phone) {
		return nil // some carriers omit the number or supply an opaque account ID
	}
	for i := range got {
		if got[i] != '*' && got[i] != phone[i] {
			return ErrPhoneMismatch
		}
	}
	return nil
}

func object(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func array(v any) []any {
	a, _ := v.([]any)
	return a
}

func number(m map[string]any, keys ...string) *float64 {
	for _, key := range keys {
		if n, err := extractNumber(m, key, false); err == nil && n != nil {
			return n
		}
	}
	return nil
}

// Keep missing metrics distinct from real zeroes. Only infer the third value
// when the carrier gave two consistent quantities in the same unit.
func allowance(kind, name, category string, total, used, remaining *float64, divisor float64) storage.TelecomAllowance {
	scale := func(v *float64) *float64 {
		if v == nil || *v < 0 {
			return nil
		}
		return divPtr(v, divisor)
	}
	total, used, remaining = scale(total), scale(used), scale(remaining)
	switch {
	case total == nil && used != nil && remaining != nil:
		total = new(*used + *remaining)
	case used == nil && total != nil && remaining != nil && *total >= *remaining:
		used = new(*total - *remaining)
	case remaining == nil && total != nil && used != nil && *total >= *used:
		remaining = new(*total - *used)
	}
	return storage.TelecomAllowance{
		Kind: kind, Name: name, Category: category,
		Total: total, Used: used, Remaining: remaining,
		Unit: map[string]string{"data": "GiB", "voice": "min", "sms": "条"}[kind],
	}
}

// Callers select non-overlapping packages before summing. An incomplete
// subtotal should not be displayed as the account's total.
func sumAllowances(items []storage.TelecomAllowance, kind string) storage.TelecomAllowance {
	var result storage.TelecomAllowance
	add := func(a, b *float64) *float64 {
		if a == nil || b == nil {
			return nil
		}
		return new(*a + *b)
	}
	for _, item := range items {
		if item.Kind != kind {
			continue
		}
		if result.Kind == "" {
			result = storage.TelecomAllowance{Kind: kind, Unit: item.Unit, Total: item.Total, Used: item.Used, Remaining: item.Remaining}
			continue
		}
		result.Total = add(result.Total, item.Total)
		result.Used = add(result.Used, item.Used)
		result.Remaining = add(result.Remaining, item.Remaining)
	}
	return result
}
