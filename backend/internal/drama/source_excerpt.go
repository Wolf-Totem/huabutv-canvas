package drama

import (
	"encoding/json"
	"fmt"
	"strings"

	"huabutv/backend/internal/model"
	"huabutv/backend/internal/production"
)

// ApplyEpisodeSourceWindows 按分集取材窗口切片原文章节，并校验所有引用章节都合法存在。
func ApplyEpisodeSourceWindows(episode *model.DramaEpisode, chapters []model.ProjectUnit) (map[string]production.SourceWindow, error) {
	if episode == nil || strings.TrimSpace(episode.SourceWindowsJSON) == "" {
		return nil, nil
	}
	var windows map[string]production.SourceWindow
	if err := json.Unmarshal([]byte(episode.SourceWindowsJSON), &windows); err != nil {
		return nil, fmt.Errorf("分集取材记录无法读取：%w", err)
	}
	matched := 0
	for index, chapter := range chapters {
		window, ok := windows[chapter.ID]
		if !ok {
			continue
		}
		start, end, err := window.Bounds(chapter.SourceText)
		if err != nil {
			return nil, fmt.Errorf("《%s》的分集取材无效：%w", chapter.Title, err)
		}
		chapters[index].SourceText = chapter.SourceText[start:end]
		matched++
	}
	if matched != len(windows) {
		return nil, fmt.Errorf("分集取材引用的原文章节已不存在或不属于本集")
	}
	return windows, nil
}
