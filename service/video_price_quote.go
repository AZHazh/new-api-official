package service

import (
	"crypto/hmac"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

type VideoPriceQuote struct {
	UserID      int                            `json:"user_id"`
	Model       string                         `json:"model"`
	Group       string                         `json:"group"`
	RequestHash string                         `json:"request_hash"`
	Price       relaycommon.VideoPriceSnapshot `json:"price"`
	ExpiresAt   int64                          `json:"expires_at"`
}

func IssueVideoPriceQuote(userID int, model, group string, body []byte, price relaycommon.VideoPriceSnapshot) (string, error) {
	quote := VideoPriceQuote{UserID: userID, Model: model, Group: group, RequestHash: fmt.Sprintf("%x", common.Sha256Raw(body)), Price: price, ExpiresAt: time.Now().Add(5 * time.Minute).Unix()}
	data, err := common.Marshal(quote)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(data)
	return payload + "." + common.GenerateHMAC("video-price-quote:"+payload), nil
}

func VerifyVideoPriceQuote(raw string, userID int, model, group string, body []byte, price relaycommon.VideoPriceSnapshot) error {
	payload, signature, ok := strings.Cut(raw, ".")
	if !ok || !hmac.Equal([]byte(signature), []byte(common.GenerateHMAC("video-price-quote:"+payload))) {
		return fmt.Errorf("invalid video price quote; request a new estimate")
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return fmt.Errorf("invalid video price quote")
	}
	var quote VideoPriceQuote
	if common.Unmarshal(data, &quote) != nil || quote.ExpiresAt <= time.Now().Unix() || quote.UserID != userID || quote.Model != model || quote.Group != group || quote.RequestHash != fmt.Sprintf("%x", common.Sha256Raw(body)) || quote.Price != price {
		return fmt.Errorf("video price quote expired or changed; request a new estimate")
	}
	return nil
}
