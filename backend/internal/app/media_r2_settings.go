package app

import (
	"encoding/json"
	"errors"
	"github.com/aws/aws-sdk-go/aws"
	awss3 "github.com/aws/aws-sdk-go/service/s3"
	"gorm.io/gorm"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/storage"
	"time"
)

const r2ProfileKey = "oss_profile_r2"
const aliyunProfileKey = "oss_profile_aliyun"

func (s *Service) readR2Profile() (ossSettingValue, error) {
	r, err := s.repo.SystemSetting(r2ProfileKey)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ossSettingValue{Provider: "s3", S3Preset: "r2", Region: "auto", CDNBaseURL: "https://huabutv.gway.dev", PathPrefix: defaultOSSPathPrefix}, nil
	}
	if err != nil {
		return ossSettingValue{}, err
	}
	var v ossSettingValue
	if err = json.Unmarshal([]byte(r.ValueJSON), &v); err != nil {
		return v, err
	}
	_, err = s.decryptOSSSettingSecrets(&v)
	return v, err
}

func (s *Service) SavedR2Setting(actor *model.User) (*PublicOSSSetting, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	v, err := s.readR2Profile()
	if err != nil {
		return nil, err
	}
	p, err := s.publicOSSSetting(nil, v, "platform", "")
	return &p, err
}

func (s *Service) SaveR2Setting(actor *model.User, req OSSSettingRequest) (*PublicOSSSetting, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	current, err := s.readR2Profile()
	if err != nil {
		return nil, err
	}
	req.Provider = "s3"
	req.S3Preset = "r2"
	req.Enabled = true
	v, err := ossSettingFromRequest(req, current)
	if err != nil {
		return nil, err
	}
	if err = s.saveStorageProfile(r2ProfileKey, actor.ID, v); err != nil {
		return nil, err
	}
	return s.SavedR2Setting(actor)
}

func (s *Service) saveStorageProfile(key, actorID string, v ossSettingValue) error {
	stored, err := s.encryptOSSSettingSecrets(v)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	return s.repo.SaveSystemSetting(&model.SystemSetting{Key: key, ValueJSON: string(raw), UpdatedBy: actorID})
}

func (s *Service) ActivateR2Setting(actor *model.User) (*PublicOSSSetting, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	v, err := s.readR2Profile()
	if err != nil {
		return nil, err
	}
	_, current, err := s.readOSSSetting()
	if err != nil {
		return nil, err
	}
	if current.Provider == "aliyun" {
		if err = s.saveStorageProfile(aliyunProfileKey, actor.ID, current); err != nil {
			return nil, err
		}
	}
	raw, _ := json.Marshal(v)
	var req OSSSettingRequest
	if err = json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	req.Enabled = true
	req.CDNAuthMode = v.Delivery.CDNAuthMode
	req.RequireCDN = v.Delivery.RequireCDN
	req.AllowPrivateProxy = v.Delivery.AllowPrivateProxy
	req.MediaDelivery = &current.MediaDelivery
	if _, err = s.TestR2Setting(actor, req); err != nil {
		return nil, err
	}
	return s.UpdateOSSSetting(actor, req)
}

func (s *Service) TestR2Setting(actor *model.User, req OSSSettingRequest) (*OSSConnectionTestResult, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	v, err := s.readR2Profile()
	if err != nil {
		return nil, err
	}
	req.Provider = "s3"
	req.S3Preset = "r2"
	next, err := ossSettingFromRequest(req, v)
	if err != nil {
		return nil, err
	}
	client, err := storage.NewS3Client(next, 30*time.Second)
	if err != nil {
		return nil, err
	}
	if _, err = client.ListObjectsV2(&awss3.ListObjectsV2Input{Bucket: aws.String(next.Bucket), MaxKeys: aws.Int64(1)}); err != nil {
		return nil, BadAuthRequest("R2列举权限检查失败，请检查桶和访问密钥权限")
	}
	return s.testOSSSetting("platform", "", actor.ID, req, v)
}

func (s *Service) RestoreAliyunSetting(actor *model.User) (*PublicOSSSetting, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	r, err := s.repo.SystemSetting(aliyunProfileKey)
	if err != nil {
		return nil, NotFound("尚未保存阿里云配置")
	}
	var v ossSettingValue
	if err = json.Unmarshal([]byte(r.ValueJSON), &v); err != nil {
		return nil, err
	}
	if _, err = s.decryptOSSSettingSecrets(&v); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(v)
	var req OSSSettingRequest
	if err = json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	req.CDNAuthMode = v.Delivery.CDNAuthMode
	req.RequireCDN = v.Delivery.RequireCDN
	req.AllowPrivateProxy = v.Delivery.AllowPrivateProxy
	return s.UpdateOSSSetting(actor, req)
}
