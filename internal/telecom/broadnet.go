// SPDX-License-Identifier: Apache-2.0
//
// Read-only China Broadnet (10099) protocol client ported from
// aixmoyu/ha-china-broadnet (Apache-2.0), observed in China Broadnet Android 2.3.3.

package telecom

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"
)

const (
	BroadnetBaseURL      = "https://app.10099.com.cn/contact-web/"
	BroadnetAppSign      = "28d64596131187ece3d44c8a79d39cd2"
	BroadnetPublicKeyB64 = "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA4QJmWsYFtBbd/yoySbBAy7pBbfrgHr2SGSOGoBukd65IUqQ9uWhvzCN9r0nWESIXWW6FR2A5adHUFFeETucXGjU61BZxbLLf0ARL4F1NkkFMUF/D3GMY401+6TK8jVMxy4vLb6EKzlyZaI8jKBJ9jh0HMli6U7JHydsXstGRUnyx8Mu11bJ3+ZMUcKe51Zi+85Ez756EdZhGTXSY7pUAvh8/0Fea6mtsOs9OLMHbGMKAOE0alN1QdfqE3QMKgB58MVwlPY7uljelSocjNxCIS58CLvu1iWFrLvsCp8t3DavyA1OD/PPcXRrNLYZgzG5304/LAqfurOpU35AaB5tOnwIDAQAB"
	broadnetUserAgent    = "okhttp/3.12.13"
	broadnetRSAChunkSize = 117
	kibPerGiB            = 1048576.0
)

var (
	phoneRegex   = regexp.MustCompile(`^1\d{10}$`)
	smsCodeRegex = regexp.MustCompile(`^\d{6}$`)
)

// BroadnetAdapter implements CarrierAdapter for China Broadnet (中国广电).
type BroadnetAdapter struct {
	baseURL    string
	httpClient *http.Client
	pubKey     *rsa.PublicKey
	now        func() time.Time
}

// NewBroadnetAdapter constructs a China Broadnet adapter with optional overrides for tests.
func NewBroadnetAdapter(httpClient *http.Client, baseURL string, pubKey *rsa.PublicKey) *BroadnetAdapter {
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = BroadnetBaseURL
	}
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	if pubKey == nil {
		pubKey = mustParseBroadnetPublicKey()
	}
	return &BroadnetAdapter{
		baseURL:    baseURL,
		httpClient: httpClient,
		pubKey:     pubKey,
		now:        time.Now,
	}
}

func mustParseBroadnetPublicKey() *rsa.PublicKey {
	der, err := base64.StdEncoding.DecodeString(BroadnetPublicKeyB64)
	if err != nil {
		panic(fmt.Sprintf("invalid broadnet public key base64: %v", err))
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		panic(fmt.Sprintf("invalid broadnet DER public key: %v", err))
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		panic("broadnet public key is not RSA")
	}
	return rsaPub
}

func (b *BroadnetAdapter) Info() CarrierInfo {
	return CarrierInfo{
		ID:          CarrierBroadnet,
		Name:        "中国广电",
		ShortName:   "广电",
		Supported:   true,
		AuthType:    "sms",
		Description: "通过手机号短信验证码登录，查询通用流量、语音、话费及账单与套餐包明细",
	}
}

// encodeRequest builds the Access MD5 header and RSA/PKCS1v15 chunk-encrypted body.
func (b *BroadnetAdapter) encodeRequest(
	payload map[string]any,
	sessionID string,
	timestampMs int64,
) (http.Header, []byte, error) {
	params := make(map[string]any, len(payload)+7)
	for k, v := range payload {
		params[k] = v
	}
	params["appSign"] = BroadnetAppSign
	params["tfChannelId"] = "1007"
	params["v"] = "2.3.3"
	params["vCode"] = 233
	params["channelId"] = "cd_20220516_503441"
	params["timestamp"] = timestampMs
	if sessionID != "" {
		params["sessionId"] = sessionID
	}

	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var canonical strings.Builder
	for i, k := range keys {
		if i > 0 {
			canonical.WriteByte('&')
		}
		canonical.WriteString(k)
		canonical.WriteByte('=')
		canonical.WriteString(formatCanonicalValue(params[k]))
	}
	sum := md5.Sum([]byte(canonical.String()))
	signature := hex.EncodeToString(sum[:])

	rawJSON, err := marshalCompactJSON(params)
	if err != nil {
		return nil, nil, err
	}

	var encrypted bytes.Buffer
	for i := 0; i < len(rawJSON); i += broadnetRSAChunkSize {
		end := i + broadnetRSAChunkSize
		if end > len(rawJSON) {
			end = len(rawJSON)
		}
		chunk, encErr := rsa.EncryptPKCS1v15(rand.Reader, b.pubKey, rawJSON[i:end])
		if encErr != nil {
			return nil, nil, fmt.Errorf("broadnet RSA encrypt failed: %w", encErr)
		}
		encrypted.Write(chunk)
	}

	packet, err := json.Marshal(map[string]string{
		"data": base64.StdEncoding.EncodeToString(encrypted.Bytes()),
	})
	if err != nil {
		return nil, nil, err
	}

	headers := http.Header{}
	headers.Set("Access", signature)
	headers.Set("Content-Type", "application/json; charset=UTF-8")
	headers.Set("User-Agent", broadnetUserAgent)
	return headers, packet, nil
}

func formatCanonicalValue(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case bool:
		if val {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprintf("%v", val)
	}
}

func marshalCompactJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func (b *BroadnetAdapter) doRequest(
	ctx context.Context,
	path string,
	payload map[string]any,
	sessionID string,
	authenticated bool,
	login bool,
) (any, error) {
	if authenticated && strings.TrimSpace(sessionID) == "" {
		return nil, fmt.Errorf("%w: no saved session", ErrAuthExpired)
	}

	sid := ""
	if authenticated {
		sid = sessionID
	}
	headers, body, err := b.encodeRequest(payload, sid, b.now().UnixMilli())
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCannotConnect, err)
	}
	req.Header = headers

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCannotConnect, err)
	}
	defer resp.Body.Close()

	// WAF 403/412 and rate limits do not prove that a session expired.
	if resp.StatusCode == http.StatusUnauthorized && authenticated {
		return nil, fmt.Errorf("%w: HTTP 401", ErrAuthExpired)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", ErrCannotConnect, resp.StatusCode)
	}

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCannotConnect, err)
	}

	dec := json.NewDecoder(bytes.NewReader(rawResp))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: non-JSON response", ErrProtocolError)
	}

	return parseBroadnetResponse(parsed, login)
}

func parseBroadnetResponse(payload any, login bool) (any, error) {
	obj, ok := payload.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: invalid response envelope", ErrProtocolError)
	}
	status := anyToString(obj["status"])
	if status == "701" {
		return nil, fmt.Errorf("%w: status 701", ErrAuthExpired)
	}
	if status != "000000" {
		if login {
			return nil, fmt.Errorf("%w: status %s", ErrInvalidCode, status)
		}
		return nil, fmt.Errorf("%w: status %s", ErrCarrierRejected, status)
	}
	data := obj["data"]
	if dataMap, ok := data.(map[string]any); ok {
		if rawCode, exists := dataMap["respCode"]; exists && rawCode != nil {
			code := anyToString(rawCode)
			if code != "0000" && code != "000000" {
				return nil, fmt.Errorf("%w: respCode %s", ErrCarrierRejected, code)
			}
		}
	}
	return data, nil
}

// RequestSMS requests a single login verification SMS. Never retry automatically.
func (b *BroadnetAdapter) RequestSMS(ctx context.Context, phone string) error {
	if !phoneRegex.MatchString(phone) {
		return errors.New("invalid phone number")
	}
	_, err := b.doRequest(
		ctx,
		"api/login/getVerifyCode",
		map[string]any{
			"appSign":    BroadnetAppSign,
			"recieveNum": phone,
			"type":       "1",
		},
		"",
		false,
		false,
	)
	return err
}

// LoginSMS exchanges a 6-digit SMS code for a China Broadnet session ID.
func (b *BroadnetAdapter) LoginSMS(ctx context.Context, phone string, code string) (*cred.TelecomCredentialPayload, error) {
	if !phoneRegex.MatchString(phone) || !smsCodeRegex.MatchString(code) {
		return nil, fmt.Errorf("%w: invalid phone or code format", ErrInvalidCode)
	}
	data, err := b.doRequest(
		ctx,
		"api/login/gwLogin",
		map[string]any{
			"appSign":       BroadnetAppSign,
			"loginType":     "1",
			"loginPhone":    phone,
			"loginPassWord": code,
			"channelType":   "1",
		},
		"",
		false,
		true,
	)
	if err != nil {
		return nil, err
	}
	dataMap, ok := data.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: login did not return object", ErrProtocolError)
	}
	sid, ok := dataMap["sessionId"].(string)
	if !ok || strings.TrimSpace(sid) == "" {
		return nil, fmt.Errorf("%w: login did not return a session", ErrProtocolError)
	}
	if returnedPhone, ok := dataMap["loginPhone"].(string); ok && returnedPhone != "" && returnedPhone != phone {
		return nil, fmt.Errorf("%w: login returned a different account", ErrProtocolError)
	}
	return &cred.TelecomCredentialPayload{
		Carrier:   CarrierBroadnet,
		SessionID: sid,
	}, nil
}

// FetchUsage fetches core usage concurrently with optional bill and resource endpoints.
// Failures in optional endpoints degrade gracefully and are recorded in Unavailable.
func (b *BroadnetAdapter) FetchUsage(
	ctx context.Context,
	phone string,
	payload *cred.TelecomCredentialPayload,
	includeBill bool,
	includeResources bool,
) (*storage.TelecomUsageSnapshot, error) {
	if payload == nil || strings.TrimSpace(payload.SessionID) == "" {
		return nil, fmt.Errorf("%w: empty session", ErrAuthExpired)
	}
	if (includeBill || includeResources) && !phoneRegex.MatchString(phone) {
		return nil, fmt.Errorf("%w: valid phone required for account details", ErrProtocolError)
	}

	var (
		wg            sync.WaitGroup
		userRaw       any
		userErr       error
		billRaw       any
		billErr       error
		resourcesRaw  any
		resourcesErr  error
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		userRaw, userErr = b.doRequest(ctx, "api/busi/qryUserInfo", map[string]any{}, payload.SessionID, true, false)
	}()

	if includeBill {
		wg.Add(1)
		go func() {
			defer wg.Done()
			billRaw, billErr = b.doRequest(
				ctx,
				"api/busi/qryBillInfo",
				map[string]any{"accessNum": phone},
				payload.SessionID,
				true,
				false,
			)
		}()
	}

	if includeResources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resourcesRaw, resourcesErr = b.doRequest(
				ctx,
				"api/busi/qryUserRes",
				map[string]any{"accessNum": phone},
				payload.SessionID,
				true,
				false,
			)
		}()
	}

	wg.Wait()

	if userErr != nil {
		return nil, userErr
	}

	snap, err := parseBroadnetUsage(userRaw, b.now())
	if err != nil {
		return nil, err
	}

	unavailable := make([]string, 0, 2)
	if includeBill {
		if billErr != nil {
			unavailable = append(unavailable, "bill")
		} else if bill, parseErr := parseBroadnetBill(billRaw); parseErr != nil {
			unavailable = append(unavailable, "bill")
		} else {
			snap.Bill = bill
		}
	}

	if includeResources {
		if resourcesErr != nil {
			unavailable = append(unavailable, "resources")
		} else if res, parseErr := parseBroadnetResources(resourcesRaw); parseErr != nil {
			unavailable = append(unavailable, "resources")
		} else {
			snap.Resources = res
		}
	}
	snap.Unavailable = unavailable

	return snap, nil
}

func parseBroadnetUsage(data any, now time.Time) (*storage.TelecomUsageSnapshot, error) {
	root, ok := data.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: missing userData", ErrProtocolError)
	}
	user, ok := root["userData"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: missing userData", ErrProtocolError)
	}

	remaining, err := extractNumber(user, "flow", true)
	if err != nil {
		return nil, err
	}
	total, err := extractNumber(user, "flowAll", false)
	if err != nil {
		return nil, err
	}
	// flowUserd matches the carrier's original field spelling.
	used, err := extractNumber(user, "flowUserd", false)
	if err != nil {
		return nil, err
	}

	for _, v := range []*float64{remaining, total, used} {
		if v != nil && *v < 0 {
			return nil, fmt.Errorf("%w: negative data allowance", ErrProtocolError)
		}
	}

	balance, err := extractNumber(user, "finBalance", false)
	if err != nil {
		return nil, err
	}
	if balance == nil {
		cents, err := extractNumber(user, "fee", false)
		if err != nil {
			return nil, err
		}
		if cents != nil {
			yuan := *cents / 100.0
			balance = &yuan
		}
	}

	voiceRem, err := extractNumber(user, "voice", false)
	if err != nil {
		return nil, err
	}
	voiceTotal, err := extractNumber(user, "voiceAll", false)
	if err != nil {
		return nil, err
	}
	voiceUsed, err := extractNumber(user, "voiceUsed", false)
	if err != nil {
		return nil, err
	}

	var stars *int
	if levelMap, ok := user["userLevel"].(map[string]any); ok {
		lvStr := anyToString(levelMap["userLevel"])
		if lvStr == "1" || lvStr == "2" || lvStr == "3" || lvStr == "4" || lvStr == "5" {
			lv, _ := strconv.Atoi(lvStr)
			stars = &lv
		}
	}

	snap := &storage.TelecomUsageSnapshot{
		PackageName:      optionalNonEmptyString(user["packName"]),
		DataRemainingGiB: divPtr(remaining, kibPerGiB),
		DataTotalGiB:     divPtr(total, kibPerGiB),
		DataUsedGiB:      divPtr(used, kibPerGiB),
		VoiceRemaining:   voiceRem,
		VoiceTotal:       voiceTotal,
		VoiceUsed:        voiceUsed,
		BalanceCNY:       balance,
		ActivatedOn:      parseOptionalDate(user["openDate"]),
		CustomerStars:    stars,
		Unavailable:      []string{},
		AuthInvalid:      false,
		LastRefreshedAt:  now.UTC().Format(time.RFC3339),
	}
	return snap, nil
}

func parseBroadnetBill(data any) (*storage.TelecomBillSummary, error) {
	root, ok := data.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: invalid account detail response", ErrProtocolError)
	}
	sections, ok := root["contentList"].([]any)
	if !ok {
		return nil, fmt.Errorf("%w: invalid account detail response", ErrProtocolError)
	}
	if _, err := extractNumber(root, "balance", true); err != nil {
		return nil, err
	}

	type labelKey struct {
		title string
		name  string
	}
	amounts := make(map[labelKey]*float64)
	for _, rawSection := range sections {
		section, ok := rawSection.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: invalid account detail section", ErrProtocolError)
		}
		items, ok := section["list"].([]any)
		if !ok {
			return nil, fmt.Errorf("%w: invalid account detail section", ErrProtocolError)
		}
		title := optionalNonEmptyString(section["title"])
		for _, rawItem := range items {
			item, ok := rawItem.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%w: invalid account detail item", ErrProtocolError)
			}
			key := labelKey{
				title: title,
				name:  optionalNonEmptyString(item["name"]),
			}
			if _, dup := amounts[key]; dup {
				return nil, fmt.Errorf("%w: duplicate account detail label", ErrProtocolError)
			}
			val, err := extractNumber(item, "value", false)
			if err != nil {
				return nil, err
			}
			amounts[key] = val
		}
	}

	return &storage.TelecomBillSummary{
		CashBalance:    amounts[labelKey{title: "账户余额", name: "现金余额"}],
		MonthlySpend:   amounts[labelKey{title: "当月消费", name: "消费合计"}],
		MonthlyPayment: amounts[labelKey{title: "当月入账", name: "缴费金额"}],
	}, nil
}

func parseBroadnetResources(data any) (*storage.TelecomResourceSummary, error) {
	root, ok := data.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: invalid allowance response", ErrProtocolError)
	}
	bean, ok := root["intfResultBean"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: invalid allowance response", ErrProtocolError)
	}
	rows, ok := bean["userResList"].([]any)
	if !ok {
		return nil, fmt.Errorf("%w: missing allowance list", ErrProtocolError)
	}

	allowances := make([]storage.TelecomAllowance, 0, len(rows))
	rolloverSum := 0.0
	rolloverUnknown := false

	for _, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: invalid allowance row", ErrProtocolError)
		}
		var kind, unit string
		var divisor float64
		switch anyToString(row["busiType"]) {
		case "5":
			kind, unit, divisor = "data", "GiB", kibPerGiB
		case "1":
			kind, unit, divisor = "voice", "min", 1
		case "2":
			kind, unit, divisor = "sms", "条", 1
		default:
			continue
		}

		total, err := extractNonNegativeScaled(row, "highFee", divisor)
		if err != nil {
			return nil, err
		}
		used, err := extractNonNegativeScaled(row, "addupValue", divisor)
		if err != nil {
			return nil, err
		}
		rem, err := extractNonNegativeScaled(row, "balance", divisor)
		if err != nil {
			return nil, err
		}

		name := optionalNonEmptyString(row["discntName"])
		if name == "" {
			name = optionalNonEmptyString(row["itemName"])
		}
		category := optionalNonEmptyString(row["busiTypeDesc"])
		validUntil := optionalNonEmptyString(row["endTime"])

		allowances = append(allowances, storage.TelecomAllowance{
			Kind:       kind,
			Name:       name,
			Category:   category,
			Total:      total,
			Used:       used,
			Remaining:  rem,
			Unit:       unit,
			ValidUntil: validUntil,
		})

		if kind == "data" && category == "结转" {
			if rem == nil {
				rolloverUnknown = true
			} else {
				rolloverSum += *rem
			}
		}
	}

	var rolloverPtr *float64
	if !rolloverUnknown {
		v := rolloverSum
		rolloverPtr = &v
	}

	return &storage.TelecomResourceSummary{
		Allowances:           allowances,
		RolloverRemainingGiB: rolloverPtr,
	}, nil
}

func extractNonNegativeScaled(m map[string]any, key string, divisor float64) (*float64, error) {
	v, err := extractNumber(m, key, false)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}
	if *v < 0 {
		return nil, fmt.Errorf("%w: negative allowance", ErrProtocolError)
	}
	scaled := *v / divisor
	return &scaled, nil
}

func extractNumber(m map[string]any, key string, required bool) (*float64, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		if required {
			return nil, fmt.Errorf("%w: missing %s", ErrProtocolError, key)
		}
		return nil, nil
	}
	switch v := raw.(type) {
	case bool:
		return nil, fmt.Errorf("%w: invalid %s", ErrProtocolError, key)
	case json.Number:
		s := strings.TrimSpace(v.String())
		if s == "" {
			if required {
				return nil, fmt.Errorf("%w: missing %s", ErrProtocolError, key)
			}
			return nil, nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("%w: invalid %s", ErrProtocolError, key)
		}
		return &f, nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("%w: invalid %s", ErrProtocolError, key)
		}
		out := v
		return &out, nil
	case int:
		out := float64(v)
		return &out, nil
	case int64:
		out := float64(v)
		return &out, nil
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			if required {
				return nil, fmt.Errorf("%w: missing %s", ErrProtocolError, key)
			}
			return nil, nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("%w: invalid %s", ErrProtocolError, key)
		}
		return &f, nil
	default:
		return nil, fmt.Errorf("%w: invalid %s", ErrProtocolError, key)
	}
}

func divPtr(v *float64, divisor float64) *float64 {
	if v == nil {
		return nil
	}
	res := *v / divisor
	return &res
}

func anyToString(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case json.Number:
		return val.String()
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	default:
		return fmt.Sprintf("%v", val)
	}
}

func optionalNonEmptyString(v any) string {
	s := strings.TrimSpace(anyToString(v))
	return s
}

func parseOptionalDate(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}
