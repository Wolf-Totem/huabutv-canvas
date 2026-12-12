package app

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"huabutv/backend/extensions/paymentmeta"
	"huabutv/backend/internal/payment"
)

// Huifu's merchant bill includes both installed adapters. Exclude a sibling's
// row only after binding it to that local order's saved merchant identity.
// Unknown merchant orders remain in reconciliation for an explicit exception.
func (s *Service) filterHuifuBillRecords(providerID string, config payment.Config, records []payment.BillRecord) ([]payment.BillRecord, error) {
	if !paymentmeta.IsHuifuNative(providerID) {
		return records, nil
	}
	filtered := make([]payment.BillRecord, 0, len(records))
	for _, record := range records {
		_, err := s.repo.PaymentOrderByMerchant(providerID, record.MerchantOrderNo)
		if err == nil {
			filtered = append(filtered, record)
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		sibling := false
		for _, other := range []string{"huifu-aggregate-native", "huifu-wechat-native", paymentmeta.OverseasProvider} {
			if other == providerID {
				continue
			}
			order, err := s.repo.PaymentOrderByMerchant(other, record.MerchantOrderNo)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			snapshot, err := s.repo.PaymentProviderConfig(order.ProviderConfigID)
			if err != nil {
				return nil, err
			}
			if snapshot.ProviderID != other || snapshot.PluginID != order.PluginID || snapshot.Version != order.ProviderConfigVersion || snapshot.PluginVersion != order.PluginVersion {
				continue
			}
			values, err := s.decryptPaymentConfig(snapshot)
			if err != nil {
				return nil, err
			}
			same := true
			for _, key := range []string{"huifuId", "sysId", "productId"} {
				if strings.TrimSpace(config[key]) == "" || strings.TrimSpace(values[key]) != strings.TrimSpace(config[key]) {
					same = false
				}
			}
			if same {
				sibling = true
				break
			}
		}
		if !sibling {
			filtered = append(filtered, record)
		}
	}
	return filtered, nil
}
