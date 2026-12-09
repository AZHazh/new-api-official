package service

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func TestVideoPriceQuoteBindsUserRequestGroupAndPrice(t *testing.T) {
	body := []byte(`{"model":"new-model","seconds":"5","metadata":{"resolution":"768p"}}`)
	price := relaycommon.VideoPriceSnapshot{UnitPriceUSD: 0.2, Seconds: 5, Resolution: "768p", GroupRatio: 1, QuotaPerUSD: 500000, ConfigVersion: 2}
	quote, err := IssueVideoPriceQuote(1, "new-model", "video", body, price)
	require.NoError(t, err)
	require.NoError(t, VerifyVideoPriceQuote(quote, 1, "new-model", "video", body, price))
	require.Error(t, VerifyVideoPriceQuote(quote, 2, "new-model", "video", body, price))
	require.Error(t, VerifyVideoPriceQuote(quote, 1, "new-model", "default", body, price))
	require.Error(t, VerifyVideoPriceQuote(quote, 1, "new-model", "video", []byte(`{"seconds":"10"}`), price))
	changed := price
	changed.ConfigVersion++
	require.Error(t, VerifyVideoPriceQuote(quote, 1, "new-model", "video", body, changed))
	require.Error(t, VerifyVideoPriceQuote(quote+"tampered", 1, "new-model", "video", body, price))
	payload, _, _ := strings.Cut(quote, ".")
	data, err := base64.RawURLEncoding.DecodeString(payload)
	require.NoError(t, err)
	var expired VideoPriceQuote
	require.NoError(t, common.Unmarshal(data, &expired))
	expired.ExpiresAt = time.Now().Add(-time.Second).Unix()
	data, err = common.Marshal(expired)
	require.NoError(t, err)
	payload = base64.RawURLEncoding.EncodeToString(data)
	quote = payload + "." + common.GenerateHMAC("video-price-quote:"+payload)
	require.Error(t, VerifyVideoPriceQuote(quote, 1, "new-model", "video", body, price))
}
