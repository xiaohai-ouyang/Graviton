// SMS form fields documented in lidapao1/2TS-Flow-Monitor (MIT), UnicomAuthClient.kt.
package telecom

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"graviton/internal/cred"
)

const (
	unicomAppHost    = "https://m.client.10010.com"
	unicomAppVersion = "android@13.0300"
	unicomLoginKey   = "MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDc+CZK9bBA9IU+gZUOc6FUGu7yO9WpTNB0PzmgFBh96Mg1WrovD1oqZ+eIF4LjvxKXGOdI79JRdve9NPhQo07+uqGQgE4imwNnRx7PFtCRryiIEcUoavuNtuRVoBAm6qdB0SrctgaqGfLgKvZHOnwTjyNqjBUxzMeQlEC2czEMSwIDAQAB"
)

func encryptUnicomField(value string) (string, error) {
	suffix, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", ErrProtocolError
	}
	return encryptLoginField(unicomLoginKey, fmt.Sprintf("%s%06d", value, suffix))
}

// One request per user action. Leave all additional verification to the carrier.
func unicomSMSForm(ctx context.Context, client *http.Client, phone, path string, form url.Values) (map[string]any, error) {
	mobile, err := encryptUnicomField(phone)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte("graviton/unicom/" + phone))
	device := fmt.Sprintf("%x", hash[:16])
	form.Set("mobile", mobile)
	form.Set("appId", "ChinaunicomMobileBusiness")
	form.Set("version", unicomAppVersion)
	form.Set("deviceId", device)
	form.Set("deviceCode", device)
	form.Set("androidId", device[8:24])
	form.Set("deviceBrand", "Graviton")
	form.Set("deviceModel", "Desktop")
	form.Set("deviceOS", "Windows")
	form.Set("keyVersion", "2")
	form.Set("isFirstInstall", "1")
	form.Set("provinceChanel", "general")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, unicomAppHost+"/mobileService/"+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, ErrCannotConnect
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "Graviton unicom{version:"+unicomAppVersion+"}")
	req.AddCookie(&http.Cookie{Name: "devicedId", Value: device})
	result, err := queryJSON(client, req)
	if err == ErrAuthExpired {
		return nil, ErrDeviceVerification
	}
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"code", "rsp_code"} {
		switch anyToString(result[key]) {
		case "ECS99998", "ECS99999", "ECS1500":
			return nil, ErrDeviceVerification
		}
	}
	if anyToString(result["type"]) == "4" || strings.Contains(anyToString(result["url"]), "/loginRisk/") {
		return nil, ErrDeviceVerification
	}
	return result, nil
}

func requestUnicomSMS(ctx context.Context, client *http.Client, phone string) error {
	reply, err := unicomSMSForm(ctx, client, phone, "sendRadomNum.htm", url.Values{"loginCodeLen": {"6"}, "send_flag": {""}})
	if err != nil {
		return err
	}
	if anyToString(reply["rsp_code"]) != "0000" && anyToString(reply["code"]) != "0" {
		return ErrCarrierRejected
	}
	return nil
}

func loginUnicomSMS(ctx context.Context, client *http.Client, phone, code string) (*cred.TelecomCredentialPayload, error) {
	password, err := encryptUnicomField(code)
	if err != nil {
		return nil, err
	}
	reply, err := unicomSMSForm(ctx, client, phone, "radomLogin.htm", url.Values{
		"password": {password}, "timestamp": {time.Now().Format("20060102150405")},
		"isRemberPwd": {"true"}, "loginStyle": {"0"}, "voice_code": {""}, "voiceoff_flag": {"1"}, "yw_code": {""},
	})
	if err != nil {
		return nil, err
	}
	if status := anyToString(reply["code"]); status != "0" && status != "0000" {
		return nil, ErrInvalidCode
	}
	for _, key := range []string{"desmobile", "mobile"} {
		if err := checkSessionPhone(phone, anyToString(reply[key])); err != nil {
			return nil, err
		}
	}

	// Keep only the two query cookies. Never persist the online renewal token.
	queryURL, _ := url.Parse(unicomAppHost + "/servicequerybusiness/")
	values := map[string]string{}
	for _, cookie := range client.Jar.Cookies(queryURL) {
		values[cookie.Name] = cookie.Value
	}
	var cookies []string
	for _, key := range []string{"ecs_token", "ecs_acc"} {
		value := values[key]
		if value == "" {
			value, _ = reply[key].(string)
		}
		if value == "" && key == "ecs_acc" {
			continue
		}
		cookie := &http.Cookie{Name: key, Value: value}
		if strings.TrimSpace(value) == "" || cookie.Valid() != nil {
			return nil, ErrProtocolError
		}
		cookies = append(cookies, cookie.String())
	}
	return &cred.TelecomCredentialPayload{Carrier: CarrierUnicom, Channel: "app", Cookie: strings.Join(cookies, "; ")}, nil
}
