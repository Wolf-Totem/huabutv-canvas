package app

import (
	"huabutv/backend/internal/channels"
	"huabutv/backend/internal/model"
)

func normalizeChannelModelTags(input []model.ChannelModelTag) ([]model.ChannelModelTag, error) {
	tags, err := channels.NormalizeModelTags(input)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	return tags, nil
}
