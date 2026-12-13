package app

import (
	"huabutv/backend/internal/drama"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/production"
)

func dramaLooksForCharacter(casts []model.DramaCast, characterID string) []model.DramaCast {
	return drama.LooksForCharacter(casts, characterID)
}

func dramaBaseCharacterID(cast model.DramaCast) string {
	return drama.BaseCharacterID(cast)
}

func dramaLookRanges(looks []model.DramaCast) []production.LookRange {
	return drama.LookRanges(looks)
}

func dramaResolveShotLook(character model.DramaCast, looks []model.DramaCast, chosenLookName string, chapters []int) string {
	return drama.ResolveShotLook(character, looks, chosenLookName, chapters)
}

func dramaLookAppearance(character, look model.DramaCast) string {
	return drama.LookAppearance(character, look)
}
