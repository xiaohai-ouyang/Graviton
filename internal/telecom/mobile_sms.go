// Web hall SMS form contract: https://login.10086.cn/platform/js/login_qr_fun.js
package telecom

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// SMSCaptcha contains only the display image and a local, single-use reference.
type SMSCaptcha struct {
	ID    string `json:"id"`
	Image string `json:"image"`
}

type mobileCaptchaSession struct {
	id     string
	client *http.Client
}

// These messages are local. Never put an upstream body, URL or token in them.
type mobileFormError struct{ code, message string }

func (e *mobileFormError) Error() string { return "[" + e.code + "] " + e.message }

var (
	errSMSNotSent        = errors.New("no SMS dispatched")
	errCaptchaRequired   = &mobileFormError{"SMS_CAPTCHA_REQUIRED", "请先填写中国移动图形验证码"}
	errCaptchaExpired    = &mobileFormError{"SMS_CAPTCHA_EXPIRED", "图形验证码已失效，请重新输入"}
	errCaptchaRejected   = &mobileFormError{"SMS_CAPTCHA_REJECTED", "图形验证码有误，请重新输入"}
	errMobileNumber      = &mobileFormError{"INVALID_PHONE", "请确认手机号是否正确，并选择号码当前所属的运营商"}
	errMobileRateLimit   = &mobileFormError{"SMS_RATE_LIMITED", "中国移动提示请求过于频繁，请稍后重试"}
	errMobileToken       = &mobileFormError{"CARRIER_REJECTED", "中国移动未能建立短信验证会话，请重新获取图形验证码"}
	errMobileUnconfirmed = &mobileFormError{"CARRIER_PROTOCOL_ERROR", "未能确认中国移动是否已发码，如已收到短信可直接输入验证码登录"}
)

func (a *smsCookieAdapter) mobileCaptcha(ctx context.Context, phone string) (*SMSCaptcha, error) {
	client := a.newLoginClient()
	if err := mobileVisit(ctx, client, mobileLoginPage()); err != nil {
		return nil, err
	}
	path := mobileLoginHost + "/captchazh.htm?type=12&timestamp=" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, ErrProtocolError
	}
	req.Header.Set("Referer", mobileLoginPage())
	raw, err := carrierResponse(client, req)
	if err == errHTTPRateLimit {
		return nil, errMobileRateLimit
	}
	if err != nil {
		return nil, err
	}
	mime := http.DetectContentType(raw)
	switch mime {
	case "image/png", "image/jpeg", "image/gif":
	default:
		return nil, ErrProtocolError
	}
	session := &mobileCaptchaSession{id: uuid.NewString(), client: client}
	a.captchas.Store(phone, session)
	time.AfterFunc(5*time.Minute, func() { a.captchas.CompareAndDelete(phone, session) })
	return &SMSCaptcha{ID: session.id, Image: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)}, nil
}

func (a *smsCookieAdapter) requestMobileSMS(ctx context.Context, phone, id, input string) error {
	if id == "" || input == "" || utf8.RuneCountInString(input) > 11 {
		return errors.Join(errSMSNotSent, errCaptchaRequired)
	}
	v, _ := a.captchas.Load(phone)
	s, _ := v.(*mobileCaptchaSession)
	if s == nil || s.id != id || !a.captchas.CompareAndDelete(phone, s) {
		return errors.Join(errSMSNotSent, errCaptchaExpired)
	}
	form, token, err := prepareMobileSMS(ctx, s.client, phone, input)
	if err != nil {
		if errors.Is(err, errMobileRateLimit) {
			return err
		}
		return errors.Join(errSMSNotSent, err)
	}
	// A timeout can still mean delivery. Keep the login session for a code
	// arriving after an uncertain response, without repeating the POST.
	_, err = mobileForm(ctx, s.client, "/sendRandomCodeAction.action", form, token)
	if err == nil || errors.Is(err, ErrCannotConnect) || errors.Is(err, errMobileUnconfirmed) {
		a.rememberSMS(phone, &smsCookieSession{client: s.client, inputCode: input})
	}
	return err
}

func prepareMobileSMS(ctx context.Context, client *http.Client, phone, input string) (url.Values, string, error) {
	verified, err := mobileForm(ctx, client, "/verifyCaptcha.htm", url.Values{"inputCode": {input}}, "")
	if err != nil {
		return nil, "", err
	}
	switch anyToString(verified["resultCode"]) {
	case "0":
	case "429":
		return nil, "", errMobileRateLimit
	case "":
		return nil, "", ErrProtocolError
	default:
		return nil, "", errCaptchaRejected
	}
	user, err := encryptLoginField(mobileLoginKey, phone)
	if err != nil {
		return nil, "", err
	}
	_, err = mobileForm(ctx, client, "/chkNumberAction.action", url.Values{
		"userName": {user}, "channelID": {"12003"}, "loginMode": {""},
	}, "")
	if err != nil {
		return nil, "", err
	}
	challenge, err := mobileForm(ctx, client, "/loadToken.action", url.Values{"userName": {user}}, "")
	if err != nil {
		return nil, "", err
	}
	for _, k := range []string{"rspCode", "code"} {
		switch anyToString(challenge[k]) {
		case "", "0000", "0":
		case "429":
			return nil, "", errMobileRateLimit
		default:
			return nil, "", errMobileToken
		}
	}
	// The PC login form reads result directly. Some gateway versions wrap it.
	token, _ := challenge["result"].(string)
	if token == "" {
		token, _ = object(challenge["result"])["token"].(string)
	}
	if token == "" {
		token, _ = challenge["token"].(string)
	}
	if strings.TrimSpace(token) == "" || strings.ContainsAny(token, "\r\n") || token == "succeed" {
		return nil, "", errMobileToken
	}
	imageCode, err := encryptLoginField(mobileLoginKey, input)
	if err != nil {
		return nil, "", err
	}
	return url.Values{"userName": {user}, "inputCode": {imageCode}, "type": {"01"}, "channelID": {"12003"}}, token, nil
}

// The PC hall returns a JSON scalar (0 means accepted), sometimes a string or
// an envelope. A successful outer status must not mask an explicit rejection.
func mobileSMSResult(raw []byte) error {
	status := strings.Trim(string(raw), "\"")
	if strings.HasPrefix(status, "{") {
		obj, err := parseCarrierJSON(raw)
		if err != nil {
			return errMobileUnconfirmed
		}
		status = ""
		for _, k := range []string{"rspCode", "code", "resultCode", "result"} {
			if obj[k] == nil {
				continue
			}
			status = anyToString(obj[k])
			if status != "0" && status != "0000" && status != "succeed" {
				break
			}
		}
	}
	switch status {
	case "0", "0000", "succeed":
		return nil
	case "1":
		return &mobileFormError{"SMS_RATE_LIMITED", "中国移动暂时无法发码，请 1 分钟后重试"}
	case "2":
		return &mobileFormError{"SMS_LIMIT_REACHED", "已达到中国移动短信验证码获取上限，请稍后再试或改用 Cookie"}
	case "3", "429":
		return errMobileRateLimit
	case "4005":
		return errors.Join(errSMSNotSent, errMobileNumber)
	case "4", "5":
		return errors.Join(errSMSNotSent, &mobileFormError{"CARRIER_REJECTED", "中国移动未接受当前网厅登录渠道，请改用 Cookie 登录"})
	case "6", "7", "8", "9":
		return errors.Join(errSMSNotSent, &mobileFormError{"CARRIER_REJECTED", "中国移动发码校验失败（" + status + "），请重新获取图形验证码"})
	case "3012":
		return errors.Join(errSMSNotSent, ErrDeviceVerification)
	default:
		return errMobileUnconfirmed
	}
}
