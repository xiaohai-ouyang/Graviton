// SMS forms and status codes: https://login.10086.cn/platform/js/login_qr_fun.js
// China Mobile web login reference (MIT):
// https://github.com/yahooor/cn-carrier-monitor/blob/main/custom_components/cn_carrier_monitor/api/mobile.py
package telecom

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"graviton/internal/cred"
)

const (
	mobileLoginHost = "https://login.10086.cn"
	mobileHome      = "https://shop.10086.cn/i/?f=home"
	mobileLoginKey  = "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAsgDq4OqxuEisnk2F0EJFmw4xKa5IrcqEYHvqxPs2" +
		"CHEg2kolhfWA2SjNuGAHxyDDE5MLtOvzuXjBx/5YJtc9zj2xR/0moesS+Vi/xtG1tkVaTCba+TV+Y5C61iyr" +
		"3FGqr+KOD4/XECu0Xky1W9ZmmaFADmZi7+6gO9wjgVpU9aLcBcw/loHOeJrCqjp7pA98hRJRY+MML8MK15mn" +
		"C4ebooOva+mJlstW6t/1lghR8WNV8cocxgcHHuXBxgns2MlACQbSdJ8c6Z3RQeRZBzyjfey6JCCfbEKouVrW" +
		"IUuPphBL3OANfgp0B+QG31bapvePTfXU48TYK0M5kE+8LgbbWQIDAQAB"
)

func mobileLoginPage() string {
	return mobileLoginHost + "/login.html?channelID=12003&backUrl=" + url.QueryEscape(mobileHome)
}

func mobileLoginDestination(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && (u.Host == "shop.10086.cn" || u.Host == "login.10086.cn")
}

// Only the interactive SSO handoff may redirect. Never forward a POST or an
// assertion to another site, even if the login response supplies the URL.
func mobileVisit(ctx context.Context, client *http.Client, target string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil || !mobileLoginDestination(req.URL) {
		return ErrProtocolError
	}
	nav := *client
	nav.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 6 || !mobileLoginDestination(r.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	resp, err := nav.Do(req)
	if err != nil {
		return ErrCannotConnect
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return errMobileRateLimit
	}
	if resp.StatusCode != 200 {
		return ErrCarrierRejected
	}
	return nil
}

func mobileForm(ctx context.Context, client *http.Client, path string, values url.Values, token string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, mobileLoginHost+path, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, ErrProtocolError
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", mobileLoginHost)
	req.Header.Set("Referer", mobileLoginPage())
	if token != "" {
		req.Header.Set("Xa-before", token)
	}
	raw, err := carrierResponse(client, req)
	if err == errHTTPRateLimit {
		return nil, errMobileRateLimit
	}
	if err == ErrAuthExpired {
		return nil, ErrDeviceVerification
	}
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimSpace(raw)
	switch path {
	case "/sendRandomCodeAction.action":
		return nil, mobileSMSResult(raw)
	case "/chkNumberAction.action":
		switch strings.Trim(string(raw), "\"") {
		case "true", "1":
			return nil, nil
		case "false", "0":
			return nil, errMobileNumber
		default:
			return nil, ErrProtocolError
		}
	}
	reply, err := parseCarrierJSON(raw)
	if anyToString(reply["code"]) == "3012" || anyToString(reply["rspCode"]) == "3012" {
		return nil, ErrDeviceVerification
	}
	return reply, err
}

func loginMobileSMS(ctx context.Context, client *http.Client, phone, code, inputCode string) (*cred.TelecomCredentialPayload, error) {
	account, err := encryptLoginField(mobileLoginKey, phone)
	if err != nil {
		return nil, err
	}
	password, err := encryptLoginField(mobileLoginKey, code)
	if err != nil {
		return nil, err
	}
	device := sha256.Sum256([]byte("graviton/mobile/" + phone))
	result, err := mobileForm(ctx, client, "/login.htm", url.Values{
		"accountType": {"01"}, "account": {account}, "password": {password}, "smsPwd": {password},
		"pwdType": {"02"}, "email_sms": {""}, "inputCode": {inputCode}, "backUrl": {mobileHome},
		"rememberMe": {"0"}, "channelID": {"12003"}, "loginMode": {""}, "protocol": {"https:"},
		"isNew": {"1"}, "deviceId": {fmt.Sprintf("%x_%x", device[:16], device[16:])}, "deviceIdSource": {"cache"},
		"timestamp": {strconv.FormatInt(time.Now().UnixMilli(), 10)},
	}, "")
	if err != nil {
		return nil, err
	}
	switch anyToString(result["code"]) {
	case "8009", "8012":
		return nil, &mobileFormError{"CARRIER_REJECTED", "中国移动已限制登录，请先在官方营业厅确认账号状态"}
	case "3014":
		return nil, ErrCarrierRejected
	}
	if anyToString(result["result"]) != "0" {
		return nil, ErrInvalidCode
	}
	target := mobileHome
	if result["islocal"] != true {
		base, err := url.Parse(anyToString(result["assertAcceptURL"]))
		artifact, _ := result["artifact"].(string)
		if err != nil || !mobileLoginDestination(base) || artifact == "" {
			return nil, ErrProtocolError
		}
		args := base.Query()
		args.Set("backUrl", mobileHome)
		args.Set("artifact", artifact)
		args.Set("type", anyToString(result["type"]))
		base.RawQuery = args.Encode()
		target = base.String()
	}
	if err := mobileVisit(ctx, client, target); err != nil {
		return nil, err
	}
	shop, _ := url.Parse(mobileHome)
	var pairs []string
	for _, c := range client.Jar.Cookies(shop) {
		pairs = append(pairs, c.String())
	}
	if len(pairs) == 0 {
		return nil, ErrAuthExpired
	}
	return &cred.TelecomCredentialPayload{Carrier: CarrierMobile, Cookie: strings.Join(pairs, "; ")}, nil
}
