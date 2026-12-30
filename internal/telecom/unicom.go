// SPDX-License-Identifier: Apache-2.0
//
// China Unicom web query formats: https://github.com/weieast1314/carrier-usage-skill
// and https://github.com/yahooor/cn-carrier-monitor.

package telecom

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"strings"

	"graviton/internal/cred"
	"graviton/internal/storage"
)

func fetchUnicom(ctx context.Context, client *http.Client, phone string, payload *cred.TelecomCredentialPayload, includeBill, includeResources bool) (*storage.TelecomUsageSnapshot, error) {
	const usagePath = "operationservice/queryOcsPackageFlowLeftContentRevisedInJune"
	const sharedFields = "externalSources=&contactCode=&serviceType=&saleChannel=&channelCode=&duanlianjieabc=&ticket=&ticketPhone=&ticketChannel="
	query := func(path, page string) (map[string]any, error) {
		host, origin := "https://mxx.client.10010.com", "https://imgxx.client.10010.com"
		form, referrer := sharedFields+"&version=WT", origin+"/"+page+"/index.html#/"
		if payload.Channel == "app" {
			host, origin = unicomAppHost, "https://img.client.10010.com"
			referrer, form = origin+"/", "version="+url.QueryEscape(unicomAppVersion)
			if path == usagePath {
				form = sharedFields + "&userNumber=&language=chinese"
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+"/servicequerybusiness/"+path, strings.NewReader(form))
		if err != nil {
			return nil, ErrCannotConnect
		}
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origin)
		req.Header.Set("Referer", referrer)
		if payload.Channel == "app" {
			req.Header.Set("X-Requested-With", "com.sinovatech.unicom.ui")
			req.Header.Set("User-Agent", "Graviton unicom{version:"+unicomAppVersion+"}")
		}
		req.Header.Set("Cookie", payload.Cookie)
		body, err := queryJSON(client, req)
		if err != nil {
			return nil, err
		}
		switch cmp.Or(anyToString(body["code"]), anyToString(body["status"])) {
		case "", "0000", "0":
			for _, key := range []string{"desmobile", "mobile"} {
				if err := checkSessionPhone(phone, anyToString(body[key])); err != nil {
					return nil, err
				}
			}
			return body, nil
		case "1001", "0004", "999998", "999999":
			return nil, ErrAuthExpired
		default:
			return nil, ErrCarrierRejected
		}
	}

	root, err := query(usagePath, "yuliangchaxunsfwt")
	if err != nil {
		return nil, err
	}
	snap := &storage.TelecomUsageSnapshot{PackageName: optionalNonEmptyString(root["packageName"])}
	items := unicomAllowances(root, snap)
	if includeResources {
		if len(items) > 0 {
			snap.Resources = &storage.TelecomResourceSummary{Allowances: items}
		} else {
			snap.Unavailable = append(snap.Unavailable, "resources")
		}
	}
	if includeBill {
		bill, err := query("balancenew/accountBalancenew.htm", "shengyuhuafeiwt2024")
		if err == ErrPhoneMismatch {
			return nil, err
		}
		balance := number(bill, "canusefeecustNew", "canusefeecust", "curntbalancecust")
		spend := number(bill, "totalrealfee", "realfeecustnew")
		payment := number(bill, "newDepositForTheMonth")
		if err != nil || (balance == nil && spend == nil && payment == nil) {
			snap.Unavailable = append(snap.Unavailable, "bill")
		} else {
			snap.BalanceCNY = balance
			if spend != nil || payment != nil {
				snap.Bill = &storage.TelecomBillSummary{MonthlySpend: spend, MonthlyPayment: payment}
			}
		}
	}
	return snap, nil
}

func unicomAllowances(root map[string]any, snap *storage.TelecomUsageSnapshot) []storage.TelecomAllowance {
	// Shared and individual packages can be distinct, but the same package
	// can also be repeated across views. Keep duplicates within one view.
	type packageKey struct {
		kind, name, category, until string
		total, used, remaining      float64
	}
	value := func(n *float64) float64 {
		if n == nil {
			return -1 // allowance has already filtered negative values.
		}
		return *n
	}
	seen := map[packageKey]int{}
	detailed := map[string]bool{}
	var items, general []storage.TelecomAllowance
	for index, source := range []string{"unshared", "shareData", "resources"} {
		groups := array(root[source])
		if group := object(root[source]); group != nil {
			groups = []any{group}
		}
		for _, entry := range groups {
			group := object(entry)
			for _, row := range array(group["details"]) {
				item := object(row)
				kind, divisor := unicomKind(cmp.Or(anyToString(item["elemType"]), anyToString(group["type"])))
				if kind == "" {
					continue
				}
				a := unicomItem(item, kind, divisor)
				if a.Total == nil && a.Used == nil && a.Remaining == nil {
					continue
				}
				key := packageKey{kind, a.Name, a.Category, a.ValidUntil, value(a.Total), value(a.Used), value(a.Remaining)}
				if src, ok := seen[key]; ok && src != index {
					continue
				}
				seen[key] = index
				detailed[kind] = true
				items = append(items, a)
				if kind == "voice" || (kind == "data" && (a.Category == "" || a.Category == "通用")) {
					general = append(general, a)
				}
			}
		}
	}
	// Older responses may expose only group-level usage and remaining amounts.
	for _, raw := range array(root["resources"]) {
		group := object(raw)
		kind, divisor := unicomKind(anyToString(group["type"]))
		if detailed[kind] || kind == "" {
			continue
		}
		general = append(general, allowance(kind, "", "", nil, number(group, "userResource"), number(group, "remainResource"), divisor))
	}
	data, voice := sumAllowances(general, "data"), sumAllowances(general, "voice")
	if total := number(root, "voiceSumresource"); total != nil && *total >= 0 {
		if used := number(root, "voiceHeadUsed"); used != nil || voice.Total == nil {
			voice = allowance("voice", "", "", total, used, nil, 1)
		}
	}
	snap.DataTotalGiB, snap.DataUsedGiB, snap.DataRemainingGiB = data.Total, data.Used, data.Remaining
	snap.VoiceTotal, snap.VoiceUsed, snap.VoiceRemaining = voice.Total, voice.Used, voice.Remaining
	return items
}

func unicomItem(item map[string]any, kind string, divisor float64) storage.TelecomAllowance {
	name := cmp.Or(optionalNonEmptyString(item["addUpItemName"]),
		optionalNonEmptyString(item["feePolicyName"]), optionalNonEmptyString(item["packageName"]))
	category := ""
	total, used, rem := number(item, "total"), number(item, "use"), number(item, "remain")
	if kind == "data" {
		category = map[string]string{"1": "通用", "2": "专属", "3": "其他"}[anyToString(item["flowType"])]
		if total != nil && *total == 0 {
			// Unlimited data is reported with a zero cap.
			total, rem = nil, nil
		}
	}
	a := allowance(kind, name, category, total, used, rem, divisor)
	a.ValidUntil = parseOptionalDate(item["endDate"])
	return a
}

func unicomKind(value string) (string, float64) {
	switch value {
	case "3", "Data", "flow":
		return "data", 1024
	case "1", "Voice":
		return "voice", 1
	case "2", "smsList":
		return "sms", 1
	}
	return "", 1
}
