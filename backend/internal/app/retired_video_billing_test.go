package app

import (
	"testing"

	"huabutv/backend/internal/model"
)

func TestLegacyVideoProfileUsesOfficialReferenceDuration(t *testing.T) {
	svc, db, channel, item, _ := newVideoTokenQuoteFixture(t)
	if err := db.Exec(`UPDATE channel_models SET reference_video_billing = true,
		capability_config_json = json_set(capability_config_json, '$.video.referenceVideoBillingBasis', 'generated_only')
		WHERE id = ?`, item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.ChannelModelPriceTier{}).Where("channel_model_id = ?", item.ID).
		Updates(map[string]any{"billing_mode": "per_second", "output_token_price_microcredits": 0, "unit_price_microcredits": 1_000_000, "reference_video_unit_price_microcredits": 2_000_000}).Error; err != nil {
		t.Fatal(err)
	}
	intent := ModelRequestIntent{Capability: "video", Inputs: map[string]int{"video": 1}, ReferenceVideoDurationsMs: []int64{8_000},
		Options: map[string]any{"vquality": "720p", "size": "16:9", "videoSeconds": 5, "videoGenerateAudio": true}}
	quote, err := svc.QuoteChannelModel(testGroupUserID(svc), ChannelModelQuoteRequest{ChannelID: channel.ID, ModelKey: item.ModelKey, Intent: intent})
	if err != nil {
		t.Fatal(err)
	}
	order, err := perSecondReferenceOrder(t, svc, channel, item, func() (int64, error) { return 8_000, nil })
	if err != nil {
		t.Fatal(err)
	}
	if quote.Quantity != 13 || order.Quantity != quote.Quantity || quote.AmountMicrocredits != 26_000_000 || order.AmountMicrocredits != quote.AmountMicrocredits {
		t.Fatalf("quote %d/%d, order %d/%d", quote.Quantity, quote.AmountMicrocredits, order.Quantity, order.AmountMicrocredits)
	}
}
