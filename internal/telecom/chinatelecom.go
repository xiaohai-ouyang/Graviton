// China Telecom protocol reference (MIT):
// https://github.com/sfairy/ha_china_comm/blob/main/custom_components/china_comm/CT/api.py
package telecom

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"
)

const ctLoginPublicKey = "MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDBkLT15ThVgz6/NOl6s8GNPofd" +
	"WzWbCkWnkaAm7O2LjkM1H7dMvzkiqdxU02jamGRHLX/ZNMCXHnPcW/sDhiFCBN18" +
	"qFvy8g6VYb9QtroI09e176s+ZCtiv7hbin2cCTj99iUpnEloZm19lwHyo69u5UMi" +
	"PMpq0/XKBO8lYhN/gwIDAQAB"

func ctDigits(s string) string {
	return strings.Map(func(r rune) rune { return r + 2 }, s)
}

// The wire format uses Beijing time, rounded down to the minute.
func ctTimestamp() string {
	return time.Now().In(time.FixedZone("CST", 8*3600)).Truncate(time.Minute).Format("20060102150405")
}

func ctRequest(ctx context.Context, client *http.Client, phone, timestamp, token string, fields map[string]string) (map[string]any, error) {
	headers := map[string]string{
		"clientType": "#12.2.0#channel50#iPhone 14 Pro#", "timestamp": timestamp,
		"shopId": "20002", "source": "110003", "sourcePassword": "Sid98s",
		"userLoginName": ctDigits(phone),
	}
	content := map[string]any{"fieldData": fields}
	var endpoint string
	if token == "" {
		endpoint = "https://appgologin.189.cn:9031/login/client/userLoginNormal"
		headers["code"] = "userLoginNormal"
		content["attach"] = "iPhone"
	} else {
		endpoint = "https://appfuwu.189.cn:9021/query/qryImportantData"
		headers["code"] = "qryImportantData"
		headers["token"] = token
	}
	result, err := ctPost(ctx, client, endpoint, headers, content, "")
	if err != nil {
		return nil, err
	}
	response := object(result["responseData"])
	for _, code := range []string{anyToString(object(result["headerInfos"])["code"]), anyToString(response["resultCode"])} {
		switch code {
		case "", "0000":
		case "3006":
			return nil, ErrDeviceVerification
		case "3005", "3007", "3008", "3009":
			return nil, ErrCarrierRejected
		case "X201", "X110", "1001", "2001", "9999":
			return nil, ErrAuthExpired
		default:
			if token == "" {
				return nil, ErrInvalidSecret
			}
			return nil, ErrCarrierRejected
		}
	}
	data := object(response["data"])
	if len(data) == 0 {
		return nil, ErrProtocolError
	}
	return data, nil
}

func ctPost(ctx context.Context, client *http.Client, endpoint string, headers map[string]string, content map[string]any, userAgent string) (map[string]any, error) {
	body, err := json.Marshal(map[string]any{"headerInfos": headers, "content": content})
	if err != nil {
		return nil, ErrProtocolError
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, ErrCannotConnect
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("Accept", "application/json")
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	return queryJSON(client, req)
}

func loginChinaTelecom(ctx context.Context, client *http.Client, phone, secret string) (*cred.TelecomCredentialPayload, error) {
	secret = strings.TrimSpace(secret)
	payload := &cred.TelecomCredentialPayload{Carrier: CarrierTelecom}
	var info map[string]any
	switch {
	case secret == "":
		return nil, ErrInvalidSecret
	case smsCodeRegex.MatchString(secret):
		// A six-digit service password is exchanged only on explicit login.
		ts := ctTimestamp()
		cipher, err := encryptLoginField(ctLoginPublicKey, "iPhone 14 15.4.0"+phone+phone+ts+secret+"0$$$0.")
		if err != nil {
			return nil, err
		}
		data, err := ctRequest(ctx, client, phone, ts, "", map[string]string{
			"phoneNum": ctDigits(phone), "authentication": ctDigits(secret),
			"loginAuthCipherAsymmertric": cipher, "loginType": "4", "accountType": "",
			"deviceUid": "3" + phone, "androidId": "", "systemVersion": "15.4.0", "isChinatelecom": "0",
		})
		if err != nil {
			return nil, err
		}
		info = object(data["loginSuccessResult"])
		if len(info) == 0 {
			return nil, ErrProtocolError
		}
	case strings.HasPrefix(secret, "{"):
		if json.Unmarshal([]byte(secret), &info) != nil {
			return nil, ErrInvalidSecret
		}
	default:
		payload.Token = secret
		return payload, nil
	}
	return ctCredential(phone, info)
}

func ctCredential(phone string, info map[string]any) (*cred.TelecomCredentialPayload, error) {
	if err := checkSessionPhone(phone, cmp.Or(anyToString(info["phoneNbr"]), anyToString(info["phonenum"]), anyToString(info["phone"]))); err != nil {
		return nil, err
	}
	payload := &cred.TelecomCredentialPayload{Carrier: CarrierTelecom}
	token, _ := info["token"].(string)
	payload.Token = strings.TrimSpace(token)
	if payload.Token == "" {
		return nil, ErrInvalidSecret
	}
	payload.ProvinceCode = cmp.Or(optionalNonEmptyString(info["provinceCode"]), optionalNonEmptyString(info["province_code"]))
	payload.CityCode = cmp.Or(optionalNonEmptyString(info["cityCode"]), optionalNonEmptyString(info["city_code"]))
	return payload, nil
}

func fetchChinaTelecom(ctx context.Context, client *http.Client, phone string, payload *cred.TelecomCredentialPayload, includeBill, includeResources bool) (*storage.TelecomUsageSnapshot, error) {
	if payload == nil || payload.Token == "" {
		return nil, ErrAuthExpired
	}
	data, err := ctRequest(ctx, client, phone, ctTimestamp(), payload.Token, map[string]string{
		"provinceCode": cmp.Or(payload.ProvinceCode, "600101"), "cityCode": cmp.Or(payload.CityCode, "8441900"),
		"account": ctDigits(phone), "shopId": "20002", "isChinatelecom": "0",
	})
	if err != nil {
		return nil, err
	}
	if err := checkSessionPhone(phone, anyToString(data["phonenum"])); err != nil {
		return nil, err
	}
	flow := object(data["flowInfo"])
	main := ctAllowance(object(flow["commonFlow"]), "data", "通用流量", kibPerGiB)
	if main.Total == nil && main.Used == nil && main.Remaining == nil {
		main = ctAllowance(object(flow["totalAmount"]), "data", "套餐总流量", kibPerGiB)
	}
	voice := ctAllowance(object(object(data["voiceInfo"])["voiceDataInfo"]), "voice", "语音通话", 1)
	balanceInfo := object(data["balanceInfo"])
	balanceData := object(balanceInfo["indexBalanceDataInfo"])
	balance := number(balanceData, "balance")
	if arrear := number(balanceData, "arrear"); balance != nil && *balance == 0 && arrear != nil && *arrear > 0 {
		balance = new(-*arrear)
	}
	snap := &storage.TelecomUsageSnapshot{
		DataRemainingGiB: main.Remaining, DataUsedGiB: main.Used, DataTotalGiB: main.Total,
		VoiceRemaining: voice.Remaining, VoiceUsed: voice.Used, VoiceTotal: voice.Total,
		BalanceCNY: balance,
	}
	if includeBill {
		spend := strings.TrimSuffix(optionalNonEmptyString(object(balanceInfo["phoneBillRegion"])["subTitleHh"]), "元")
		if cost := number(map[string]any{"amount": spend}, "amount"); cost != nil {
			snap.Bill = &storage.TelecomBillSummary{MonthlySpend: cost}
		} else {
			snap.Unavailable = append(snap.Unavailable, "bill")
		}
	}
	if includeResources {
		smsInfo := object(data["smsInfo"])
		sms := object(smsInfo["smsDataInfo"])
		if len(sms) == 0 {
			sms = object(smsInfo["dataInfo"])
		}
		// Itemized packages can overlap the summary. Never add them to commonFlow.
		items := ctFlowItems(array(flow["flowList"]))
		if len(items) == 0 {
			items = append(items, main, ctAllowance(object(flow["specialAmount"]), "data", "定向流量", kibPerGiB))
		}
		resources := &storage.TelecomResourceSummary{}
		for _, item := range append(items, voice, ctAllowance(sms, "sms", "短信", 1)) {
			if item.Total != nil || item.Used != nil || item.Remaining != nil {
				resources.Allowances = append(resources.Allowances, item)
			}
		}
		snap.Resources = resources
	}
	return snap, nil
}

func ctAllowance(row map[string]any, kind, name string, divisor float64) storage.TelecomAllowance {
	return allowance(kind, name, "", number(row, "total", "totalAmount"), number(row, "used", "usedAmount"), number(row, "balance", "remainAmount"), divisor)
}

func ctFlowItems(rows []any) []storage.TelecomAllowance {
	var items []storage.TelecomAllowance
	for _, raw := range rows {
		row := object(raw)
		title := optionalNonEmptyString(row["title"])
		if !strings.Contains(title, "流量") || !strings.Contains(anyToString(row["leftTitle"]), "已用") ||
			!strings.Contains(anyToString(row["rightTitle"]), "剩余") {
			continue
		}
		used, remaining := ctFlowGiB(row["leftTitleHh"]), ctFlowGiB(row["rightTitleHh"])
		if used != nil || remaining != nil {
			items = append(items, allowance("data", title, "", nil, used, remaining, 1))
		}
	}
	return items
}

func ctFlowGiB(v any) *float64 {
	raw := strings.ToUpper(optionalNonEmptyString(v))
	divisor := kibPerGiB
	for unit, scale := range map[string]float64{"KB": kibPerGiB, "MB": 1024, "GB": 1, "TB": 1.0 / 1024} {
		if strings.HasSuffix(raw, unit) {
			raw, divisor = strings.TrimSuffix(raw, unit), scale
			break
		}
	}
	return divPtr(number(map[string]any{"size": raw}, "size"), divisor)
}
