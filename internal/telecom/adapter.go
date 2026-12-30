package telecom

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"
)

// Each carrier supports usage queries and one or more login methods.
type CarrierAdapter interface {
	Info() CarrierInfo
	FetchUsage(context.Context, string, *cred.TelecomCredentialPayload, bool, bool) (*storage.TelecomUsageSnapshot, error)
}

type smsAdapter interface {
	CarrierAdapter
	RequestSMS(ctx context.Context, phone string) error
	LoginSMS(ctx context.Context, phone, code string) (*cred.TelecomCredentialPayload, error)
}

type credentialAdapter interface {
	CarrierAdapter
	LoginCredential(ctx context.Context, phone, secret string) (*cred.TelecomCredentialPayload, error)
}

// Keep each phone's pre-login cookies isolated and short-lived. Only the
// successful, validated session will reach the credential store.
type smsCookieAdapter struct {
	*sessionAdapter
	captchas sync.Map // phone -> *mobileCaptchaSession, awaiting manual input
	pending  sync.Map // phone -> *smsCookieSession, awaiting a text message
}

type smsCookieSession struct {
	client    *http.Client
	inputCode string // China Mobile reuses the image code on the login form.
}

func (a *smsCookieAdapter) newLoginClient() *http.Client {
	client := *a.client
	client.Jar, _ = cookiejar.New(nil)
	return &client
}

func (a *smsCookieAdapter) rememberSMS(phone string, session *smsCookieSession) {
	a.pending.Store(phone, session)
	time.AfterFunc(10*time.Minute, func() { a.pending.CompareAndDelete(phone, session) })
}

func (a *smsCookieAdapter) RequestSMS(ctx context.Context, phone string) error {
	if a.info.ID == CarrierMobile {
		return errCaptchaRequired
	}
	client := a.newLoginClient()
	if err := requestUnicomSMS(ctx, client, phone); err != nil {
		return err
	}
	a.rememberSMS(phone, &smsCookieSession{client: client})
	return nil
}

func (a *smsCookieAdapter) LoginSMS(ctx context.Context, phone, code string) (*cred.TelecomCredentialPayload, error) {
	value, ok := a.pending.Load(phone)
	if !ok {
		return nil, ErrInvalidCode
	}
	session := value.(*smsCookieSession)
	var payload *cred.TelecomCredentialPayload
	var err error
	if a.info.ID == CarrierMobile {
		payload, err = loginMobileSMS(ctx, session.client, phone, code, session.inputCode)
	} else {
		payload, err = loginUnicomSMS(ctx, session.client, phone, code)
	}
	if err == nil {
		a.pending.CompareAndDelete(phone, session)
	}
	return payload, err
}

type sessionAdapter struct {
	info   CarrierInfo
	client *http.Client
	fetch  func(context.Context, *http.Client, string, *cred.TelecomCredentialPayload, bool, bool) (*storage.TelecomUsageSnapshot, error)
}

func (a *sessionAdapter) Info() CarrierInfo { return a.info }

func (a *sessionAdapter) LoginCredential(ctx context.Context, phone, secret string) (*cred.TelecomCredentialPayload, error) {
	if secret == "" || strings.ContainsAny(secret, "\r\n") {
		return nil, ErrInvalidSecret
	}
	if a.info.ID == CarrierTelecom {
		return loginChinaTelecom(ctx, a.client, phone, secret)
	}
	if strings.HasPrefix(strings.ToLower(secret), "cookie:") {
		secret = strings.TrimSpace(secret[len("cookie:"):])
	}
	// Validate the complete header. Keep the original order and any '=' in values.
	if _, err := http.ParseCookie(secret); err != nil {
		return nil, ErrInvalidSecret
	}
	return &cred.TelecomCredentialPayload{Carrier: a.info.ID, Cookie: secret}, nil
}

func (a *sessionAdapter) FetchUsage(ctx context.Context, phone string, payload *cred.TelecomCredentialPayload, bill, resources bool) (*storage.TelecomUsageSnapshot, error) {
	if payload == nil || payload.Carrier != a.info.ID ||
		(a.info.ID == CarrierTelecom && payload.Token == "") ||
		(a.info.ID != CarrierTelecom && payload.Cookie == "") {
		return nil, ErrAuthExpired
	}
	snap, err := a.fetch(ctx, a.client, phone, payload, bill, resources)
	if err != nil {
		return nil, err
	}
	if snap == nil || (snap.DataRemainingGiB == nil && snap.DataUsedGiB == nil && snap.VoiceRemaining == nil && snap.VoiceUsed == nil) {
		return nil, ErrProtocolError
	}
	snap.LastRefreshedAt = time.Now().UTC().Format(time.RFC3339)
	return snap, nil
}

var DefaultCarrierOrder = []string{CarrierBroadnet, CarrierTelecom, CarrierUnicom, CarrierMobile}

func defaultAdapters() []CarrierAdapter {
	client := newCarrierClient()
	return []CarrierAdapter{
		NewBroadnetAdapter(client, "", nil),
		&chinaTelecomAdapter{sessionAdapter: &sessionAdapter{
			info: CarrierInfo{ID: CarrierTelecom, Name: "中国电信", ShortName: "电信", Supported: true,
				AuthType: "sms_password_token", Description: "可输入 6 位服务密码或已有的电信登录 Token。服务密码仅用于本次登录。"},
			client: client, fetch: fetchChinaTelecom,
		}},
		&smsCookieAdapter{
			sessionAdapter: &sessionAdapter{
				info: CarrierInfo{ID: CarrierUnicom, Name: "中国联通", ShortName: "联通", Supported: true,
					AuthType: "sms_cookie", Description: "登录联通网上营业厅，打开余量查询，复制 mxx.client.10010.com 查询请求的 Cookie。"},
				client: client, fetch: fetchUnicom,
			},
		},
		&smsCookieAdapter{
			sessionAdapter: &sessionAdapter{
				info: CarrierInfo{ID: CarrierMobile, Name: "中国移动", ShortName: "移动", Supported: true,
					AuthType: "sms_cookie", Description: "登录移动网上营业厅，打开套餐余量，复制 shop.10086.cn 查询请求的 Cookie。"},
				client: client, fetch: fetchMobile,
			},
		},
	}
}
