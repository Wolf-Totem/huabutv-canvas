package repository

import (
	"context"
	"strings"

	"huabutv/backend/internal/model"
)

// EncryptedSecretRecord 仅携带用于启动自检的非敏感定位字段与原始密文（由上层用本机密钥验签）。
type EncryptedSecretRecord struct {
	Table    string
	RecordID string
	Field    string
	Value    string
	IsJSON   bool
}

// ListEncryptedSecretRecords 扫描当前数据库中 4 张存放加密凭据的核心表，
// 供启动自检核对每条 enc:v1: 密文能否被本机 .settings-key 正常解密。
func (r *Repository) ListEncryptedSecretRecords(ctx context.Context) ([]EncryptedSecretRecord, error) {
	const prefix = "enc:v1:"
	records := make([]EncryptedSecretRecord, 0, 32)
	db := r.db.WithContext(ctx)

	var channels []struct {
		ID        string
		APIKey    string
		SecretKey string
	}
	if err := db.Model(&model.ModelChannel{}).
		Select("id", "api_key", "secret_key").
		Where("api_key LIKE ? OR secret_key LIKE ?", prefix+"%", prefix+"%").
		Order("id asc").
		Find(&channels).Error; err != nil {
		return nil, err
	}
	for _, ch := range channels {
		if strings.HasPrefix(strings.TrimSpace(ch.APIKey), prefix) {
			records = append(records, EncryptedSecretRecord{Table: "model_channels", RecordID: ch.ID, Field: "api_key", Value: ch.APIKey})
		}
		if strings.HasPrefix(strings.TrimSpace(ch.SecretKey), prefix) {
			records = append(records, EncryptedSecretRecord{Table: "model_channels", RecordID: ch.ID, Field: "secret_key", Value: ch.SecretKey})
		}
	}

	var payments []struct {
		ID           string
		ProviderID   string
		ConfigCipher string
	}
	if err := db.Model(&model.PaymentProviderConfig{}).
		Select("id", "provider_id", "config_cipher").
		Where("config_cipher LIKE ?", prefix+"%").
		Order("id asc").
		Find(&payments).Error; err != nil {
		return nil, err
	}
	for _, pay := range payments {
		if strings.HasPrefix(strings.TrimSpace(pay.ConfigCipher), prefix) {
			targetID := pay.ID
			if strings.TrimSpace(pay.ProviderID) != "" {
				targetID = pay.ProviderID + "/" + pay.ID
			}
			records = append(records, EncryptedSecretRecord{Table: "payment_provider_configs", RecordID: targetID, Field: "config_cipher", Value: pay.ConfigCipher})
		}
	}

	var storages []struct {
		ID        string
		Provider  string
		ValueJSON string
	}
	if err := db.Model(&model.StorageLocation{}).
		Select("id", "provider", "value_json").
		Where("value_json LIKE ?", "%"+prefix+"%").
		Order("id asc").
		Find(&storages).Error; err != nil {
		return nil, err
	}
	for _, st := range storages {
		targetID := st.ID
		if strings.TrimSpace(st.Provider) != "" {
			targetID = st.Provider + "/" + st.ID
		}
		records = append(records, EncryptedSecretRecord{Table: "storage_locations", RecordID: targetID, Field: "value_json", Value: st.ValueJSON, IsJSON: true})
	}

	var settings []struct {
		Key       string
		ValueJSON string
	}
	if err := db.Model(&model.SystemSetting{}).
		Select("key", "value_json").
		Where("value_json LIKE ?", "%"+prefix+"%").
		Order("key asc").
		Find(&settings).Error; err != nil {
		return nil, err
	}
	for _, item := range settings {
		records = append(records, EncryptedSecretRecord{Table: "system_settings", RecordID: item.Key, Field: "value_json", Value: item.ValueJSON, IsJSON: true})
	}

	return records, nil
}
