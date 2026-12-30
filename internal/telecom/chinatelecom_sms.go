// SMS login and interactive puzzle protocol reference (MIT):
// https://github.com/MADAO-NW/ChinaTelecomAssistant/tree/main/internal/auth
package telecom

import (
	"context"
	"crypto/aes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"graviton/internal/cred"

	"github.com/google/uuid"
)

const ctSMSClientType = "#13.4.0#channel50#iPhone 14 Pro#"

var (
	errSMSPuzzle      = errors.New("interactive verification required")
	errPuzzleExpired  = errors.New("verification expired")
	errPuzzleRejected = errors.New("verification rejected")
)

// Only the pictures and a local correlation ID cross the Wails bridge.
type SMSPuzzle struct {
	ID         string `json:"id"`
	Background string `json:"background"`
	Piece      string `json:"piece"`
}

type SliderPoint struct {
	Position float64 `json:"position"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	TimeMs   int64   `json:"timeMs"`
}

type chinaTelecomAdapter struct {
	*sessionAdapter
	pending sync.Map // phone -> *ctSMSAttempt
}

type ctSMSAttempt struct {
	mu                  sync.Mutex
	deviceID            string
	sent                bool
	needsPuzzle         bool
	puzzleID, key, sign string
	extra               []byte
}

func (a *chinaTelecomAdapter) attempt(phone string) *ctSMSAttempt {
	v, _ := a.pending.Load(phone)
	s, _ := v.(*ctSMSAttempt)
	return s
}

func (a *chinaTelecomAdapter) smsCall(ctx context.Context, phone, operation, timestamp string, fields map[string]string) (map[string]any, error) {
	endpoint := "https://appgologin.189.cn:9031/login/client/" + operation
	headers := map[string]string{
		"clientType": ctSMSClientType, "code": operation, "timestamp": timestamp,
		"shopId": "20002", "source": "110003", "sourcePassword": "Sid98s", "userLoginName": ctDigits(phone),
	}
	content := map[string]any{"attach": "iPhone", "fieldData": fields}
	result, err := ctPost(ctx, a.client, endpoint, headers, content, "CTPocket/13.4.0 (iPhone; iOS 17.0; Scale/3.00)")
	if err != nil {
		return nil, err
	}
	response := object(result["responseData"])
	status := anyToString(response["resultCode"])
	switch status {
	case "0", "0000":
		return object(response["data"]), nil
	case "122001":
		return nil, errSMSPuzzle
	case "3006":
		return nil, ErrDeviceVerification
	case "3007", "3008", "3009":
		return nil, ErrCarrierRejected
	case "":
		return nil, ErrProtocolError
	}
	switch operation {
	case "verificationSliderPicture":
		return nil, errPuzzleRejected
	case "userLoginNormal":
		return nil, ErrInvalidCode
	}
	return nil, ErrCarrierRejected
}

func ctSMSNow() string {
	return time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102150405")
}

func (a *chinaTelecomAdapter) RequestSMS(ctx context.Context, phone string) error {
	var deviceID, key, sign string
	if prior := a.attempt(phone); prior != nil {
		prior.mu.Lock()
		defer prior.mu.Unlock()
		deviceID = prior.deviceID
		// Only a continuation of the same send may use the puzzle proof.
		if !prior.sent {
			if prior.needsPuzzle {
				return errSMSPuzzle
			}
			key, sign = prior.key, prior.sign
		}
		prior.sent, prior.needsPuzzle = false, false
		prior.key, prior.sign, prior.extra = "", "", nil
		a.pending.CompareAndDelete(phone, prior)
	} else {
		deviceID = strings.ToUpper(uuid.NewString())
	}
	_, err := a.smsCall(ctx, phone, "getLoginRandomCode", ctSMSNow(), map[string]string{
		"phoneNum": ctDigits(phone), "deviceUid": ctDigits(deviceID),
		"scene": "55", "key": key, "signSignatureString": sign,
		"imsi": "", "payType": "", "salesProdId": "", "validationCode": "",
	})
	s := &ctSMSAttempt{deviceID: deviceID, sent: err == nil, needsPuzzle: errors.Is(err, errSMSPuzzle)}
	if s.sent {
		s.sign = sign
	} else if !s.needsPuzzle {
		return err
	}
	// A freshly issued code gets its own lifetime, even for a late resend.
	a.pending.Store(phone, s)
	time.AfterFunc(10*time.Minute, func() { a.pending.CompareAndDelete(phone, s) })
	return err
}

func (a *chinaTelecomAdapter) LoginSMS(ctx context.Context, phone, code string) (*cred.TelecomCredentialPayload, error) {
	s := a.attempt(phone)
	if s == nil {
		return nil, ErrInvalidCode
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.sent {
		return nil, ErrInvalidCode
	}
	if s.needsPuzzle {
		return nil, errSMSPuzzle
	}
	ts := ctSMSNow()
	var nonce [6]byte
	rand.Read(nonce[:])
	cipher, err := encryptLoginField(ctLoginPublicKey, fmt.Sprintf("iPhone 14 15.4.%x%s%s%s0$$$0.", nonce, phone, ts, code))
	if err != nil {
		return nil, err
	}
	fields := map[string]string{
		"phoneNum": ctDigits(phone), "authentication": base64.StdEncoding.EncodeToString([]byte(ctDigits(code))),
		"loginAuthCipherAsymmertric": cipher, "loginType": "2", "accountType": "",
		"deviceUid": s.deviceID, "systemVersion": "15.4.0", "isChinatelecom": "0",
	}
	if s.sign != "" {
		fields["signSignatureString"] = s.sign
	}
	data, err := a.smsCall(ctx, phone, "userLoginNormal", ts, fields)
	if err != nil {
		s.needsPuzzle = errors.Is(err, errSMSPuzzle)
		return nil, err
	}
	s.sent, s.sign, s.key = false, "", ""
	a.pending.CompareAndDelete(phone, s)
	info := object(data["loginSuccessResult"])
	if info == nil || info["token"] == nil {
		return nil, ErrProtocolError
	}
	return ctCredential(phone, info)
}

func (a *chinaTelecomAdapter) puzzle(ctx context.Context, phone string) (*SMSPuzzle, error) {
	s := a.attempt(phone)
	if s == nil {
		return nil, errPuzzleExpired
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.needsPuzzle {
		return nil, errPuzzleExpired
	}
	data, err := a.smsCall(ctx, phone, "getSliderVerificationPicture", ctSMSNow(), map[string]string{
		"account": ctDigits(phone), "deviceUid": ctDigits(s.deviceID), "scene": "1", "clientType": ctSMSClientType,
	})
	if err != nil {
		return nil, err
	}
	key, _ := data["key"].(string)
	extra, err := base64.StdEncoding.DecodeString(anyToString(data["extra"]))
	if err != nil || key == "" {
		return nil, ErrProtocolError
	}
	if _, err := aes.NewCipher(extra); err != nil {
		return nil, ErrProtocolError
	}
	background := ctPicture(data["backgroundImg"])
	piece := ctPicture(data["sliderImg"])
	if background == "" || piece == "" {
		return nil, ErrProtocolError
	}
	s.puzzleID, s.key, s.extra, s.sign = uuid.NewString(), key, extra, ""
	return &SMSPuzzle{ID: s.puzzleID, Background: background, Piece: piece}, nil
}

func ctPicture(value any) string {
	encoded, _ := value.(string)
	if strings.HasPrefix(encoded, "data:image/") {
		_, encoded, _ = strings.Cut(encoded, ",")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	switch mime := http.DetectContentType(raw); mime {
	case "image/png", "image/jpeg":
		return "data:" + mime + ";base64," + encoded
	}
	return ""
}

// Serialize only the user's actual drag points. The carrier validates alignment.
func (a *chinaTelecomAdapter) verifyPuzzle(ctx context.Context, phone, id string, points []SliderPoint) error {
	s := a.attempt(phone)
	if s == nil || id == "" {
		return errPuzzleExpired
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.needsPuzzle || s.puzzleID != id {
		return errPuzzleExpired
	}
	if len(points) < 2 || len(points) > 4096 {
		return errPuzzleRejected
	}
	first, last := points[0], points[len(points)-1]
	if last.TimeMs <= first.TimeMs || last.Position <= 0 || last.Position > 1 || math.IsNaN(last.Position) {
		return errPuzzleRejected
	}
	track := make([]string, 0, len(points))
	for i, p := range points {
		if i > 0 && p.TimeMs < points[i-1].TimeMs {
			return errPuzzleRejected
		}
		track = append(track, fmt.Sprintf("%.3f#%.3f#%d", p.X, p.Y, p.TimeMs-first.TimeMs))
	}
	// This endpoint specifies AES-ECB with PKCS#7 padding and a per-puzzle key.
	block, err := aes.NewCipher(s.extra)
	if err != nil {
		return ErrProtocolError
	}
	encode := func(value string) string {
		n := aes.BlockSize - len(value)%aes.BlockSize
		b := []byte(value + strings.Repeat(string(rune(n)), n))
		for i := 0; i < len(b); i += aes.BlockSize {
			block.Encrypt(b[i:], b[i:])
		}
		return base64.StdEncoding.EncodeToString(b)
	}
	s.puzzleID, s.extra = "", nil
	data, err := a.smsCall(ctx, phone, "verificationSliderPicture", ctSMSNow(), map[string]string{
		"account": ctDigits(phone), "deviceUid": ctDigits(s.deviceID), "clientType": ctSMSClientType,
		"key": s.key, "scene": "1", "shopId": "20002",
		"distance": encode(fmt.Sprintf("%.4f", last.Position)), "slidingTrack": encode(strings.Join(track, "，")),
		"startTime": encode(strconv.FormatInt(first.TimeMs, 10)), "endTime": encode(strconv.FormatInt(last.TimeMs, 10)),
	})
	if err != nil {
		return err
	}
	sign, _ := data["signSignatureString"].(string)
	if sign == "" {
		return errPuzzleRejected
	}
	s.sign, s.needsPuzzle = sign, false
	return nil
}
