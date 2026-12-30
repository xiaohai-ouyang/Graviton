// China Mobile web query formats (MIT):
// https://github.com/lidapao1/2TS-Flow-Monitor/tree/HEAD/app/src/main/java/com/iosflow/monitor/network
package telecom

import (
	"bytes"
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"
)

func fetchMobile(ctx context.Context, client *http.Client, phone string, payload *cred.TelecomCredentialPayload, includeBill, includeResources bool) (*storage.TelecomUsageSnapshot, error) {
	query := func(path string) (any, error) {
		url := fmt.Sprintf("https://shop.10086.cn/i/v1/%s?_=%d", path, time.Now().UnixMilli())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, ErrCannotConnect
		}
		req.Header.Set("Referer", "https://shop.10086.cn/i/?f=packremainqry")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Cookie", payload.Cookie)
		body, err := queryJSON(client, req)
		if err != nil {
			return nil, err
		}
		switch anyToString(body["retCode"]) {
		case "000000", "0":
			return mobileResponse(body)
		case "500003", "400001", "000004", "401", "403":
			return nil, ErrAuthExpired
		case "":
			return nil, ErrProtocolError
		default:
			return nil, ErrCarrierRejected
		}
	}

	login, err := query("auth/loginfo")
	if err != nil {
		return nil, err
	}
	if err := checkSessionPhone(phone, anyToString(object(login)["loginValue"])); err != nil {
		return nil, err
	}
	plan, err := query("fee/planbal/" + phone)
	if err != nil {
		return nil, err
	}
	items := mobileAllowances(plan)
	var general, rollover []storage.TelecomAllowance
	for _, item := range items {
		if item.Category != "定向" {
			general = append(general, item)
		}
		if item.Category == "结转" {
			rollover = append(rollover, item)
		}
	}
	data, voice := sumAllowances(general, "data"), sumAllowances(general, "voice")
	snap := &storage.TelecomUsageSnapshot{
		DataTotalGiB: data.Total, DataUsedGiB: data.Used, DataRemainingGiB: data.Remaining,
		VoiceTotal: voice.Total, VoiceUsed: voice.Used, VoiceRemaining: voice.Remaining,
	}
	if includeResources {
		snap.Resources = &storage.TelecomResourceSummary{
			Allowances: items, RolloverRemainingGiB: sumAllowances(rollover, "data").Remaining,
		}
	}
	// A package name or balance lookup can fail independently of usage.
	if meta, err := query("busi/plan/" + phone); err == nil {
		m := object(meta)
		snap.PackageName = cmp.Or(optionalNonEmptyString(m["curPlanName"]), optionalNonEmptyString(m["mainProdName"]), optionalNonEmptyString(m["planName"]))
	}
	if includeBill {
		bill, err := query("fee/real/" + phone)
		snap.BalanceCNY = number(object(bill), "realBalanceFee", "curFee", "curFeeTotal", "balance")
		spent := number(object(bill), "realFee")
		if err != nil || (snap.BalanceCNY == nil && spent == nil) {
			snap.Unavailable = append(snap.Unavailable, "bill")
		} else {
			snap.Bill = &storage.TelecomBillSummary{MonthlySpend: spent}
		}
	}
	return snap, nil
}

// The web hall returns either data directly or a base64-wrapped outParam.
// The latter contains JSON or the base64 AES-CBC payload defined by the client.
func mobileResponse(body map[string]any) (any, error) {
	data := body["data"]
	encoded := cmp.Or(anyToString(object(data)["outParam"]), anyToString(body["outParam"]))
	if encoded == "" {
		return data, nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrProtocolError
	}
	raw = bytes.TrimSpace(raw)
	if !bytes.HasPrefix(raw, []byte("{")) && !bytes.HasPrefix(raw, []byte("[")) {
		buf, err := base64.StdEncoding.DecodeString(string(raw))
		if err != nil || len(buf) == 0 || len(buf)%aes.BlockSize != 0 {
			return nil, ErrProtocolError
		}
		key := []byte("043AOQGK6ykklyZA")
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, ErrProtocolError
		}
		cipher.NewCBCDecrypter(block, key).CryptBlocks(buf, buf)
		pad := int(buf[len(buf)-1])
		if pad == 0 || pad > aes.BlockSize || !bytes.HasSuffix(buf, bytes.Repeat([]byte{byte(pad)}, pad)) {
			return nil, ErrProtocolError
		}
		raw = buf[:len(buf)-pad]
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, ErrProtocolError
	}
	return decoded, nil
}

func mobileAllowances(plan any) []storage.TelecomAllowance {
	sections := array(plan)
	if sections == nil {
		sections = array(object(plan)["planRemain"])
		if sections == nil {
			sections = []any{plan}
		}
	}
	var items []storage.TelecomAllowance
	for _, raw := range sections {
		section := object(raw)
		if anyToString(section["type"]) == "2" { // 套餐外
			continue
		}
		meals := array(section["arr"])
		if meals == nil {
			meals = []any{raw}
		}
		for _, meal := range meals {
			name := optionalNonEmptyString(object(meal)["mealName"])
			for _, res := range array(object(meal)["resInfos"]) {
				// A parent resource can repeat its children's totals.
				rows := array(object(res)["secResInfos"])
				if len(rows) == 0 {
					rows = []any{res}
				}
				for _, row := range rows {
					item := mobileAllowance(name, object(res), object(row))
					if item.Total != nil || item.Used != nil || item.Remaining != nil {
						items = append(items, item)
					}
				}
			}
		}
	}
	return items
}

func mobileAllowance(meal string, parent, row map[string]any) storage.TelecomAllowance {
	info := object(row["resConInfo"])
	if info == nil {
		info = row
	}
	code := cmp.Or(anyToString(row["resCode"]), anyToString(parent["resCode"]))
	unit := strings.ToUpper(cmp.Or(anyToString(info["unit"]), anyToString(row["unit"]), anyToString(parent["unit"])))
	label := optionalNonEmptyString(row["resConName"])
	name := strings.TrimPrefix(label, "10-")
	if meal != "" && name != "" && meal != name && name != "移动数据流量" {
		name = meal + " · " + name
	} else {
		name = cmp.Or(meal, name)
	}
	kind, category, divisor := "", "", 1.0
	switch {
	case code == "01" || code == "" && (unit == "01" || strings.Contains(label, "主叫") || strings.Contains(label, "语音")):
		kind = "voice"
	case code == "02" || code == "" && unit == "02":
		kind = "sms"
	case code == "04" || code == "" && strings.Contains(label, "流量"):
		kind = "data"
		switch unit {
		case "03", "3", "KB", "K":
			divisor = kibPerGiB
		case "", "04", "4", "MB", "M":
			divisor = 1024
		case "05", "5", "GB", "G":
		default:
			return storage.TelecomAllowance{}
		}
		switch {
		case strings.HasPrefix(label, "10-"), strings.Contains(name, "定向"), strings.Contains(name, "专属"), strings.Contains(name, "免流"):
			category = "定向"
		case strings.Contains(name, "结转"):
			category = "结转"
		}
	default:
		return storage.TelecomAllowance{}
	}
	item := allowance(kind, name, category, number(info, "totalMeal"), number(info, "useMeal"), number(info, "balMeal"), divisor)
	item.ValidUntil = optionalNonEmptyString(info["expireDate"])
	return item
}
