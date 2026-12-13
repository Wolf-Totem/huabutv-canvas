package app

import (
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/gorm"

	"huabutv/backend/internal/drama"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/production"
	"huabutv/backend/internal/repository"
)

func applyEpisodeSourceWindows(episode *model.DramaEpisode, chapters []model.ProjectUnit) (map[string]production.SourceWindow, error) {
	return drama.ApplyEpisodeSourceWindows(episode, chapters)
}

func (r *dramaRun) loadEpisodeSources(episode *model.DramaEpisode) ([]production.Chapter, error) {
	units, err := r.s.repo.DramaChaptersByIDs(r.project.ID, decodeStringList(episode.ChapterIDsJSON))
	if err != nil {
		return nil, err
	}
	windows, err := applyEpisodeSourceWindows(episode, units)
	if err != nil {
		return nil, err
	}
	chapters := dramaSourceChapters(units)
	for index := range chapters {
		chapters[index].RevisitReason = strings.TrimSpace(windows[chapters[index].ID].RevisitReason)
	}
	return chapters, nil
}

func retryInvalidDramaPlan(repo *repository.Repository, row *model.DramaProduction) error {
	if row.PlanDone {
		return nil
	}
	job, err := repo.LatestDramaJob(row.ProjectID, model.DramaJobPlan, "")
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil || job.Status != model.DramaJobFailed {
		return err
	}
	var payload dramaPlanPayload
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return err
	}
	if payload.InvalidOutput == "" || payload.Start != row.PlanCursor {
		return nil
	}
	previousTask := job.TaskID
	job.Status, job.TaskID, job.Error = model.DramaJobQueued, "", ""
	job.StartedAt, job.FinishedAt = nil, nil
	job.Attempt++
	return repo.BindDramaJobTask(job, model.DramaJobFailed, previousTask)
}
