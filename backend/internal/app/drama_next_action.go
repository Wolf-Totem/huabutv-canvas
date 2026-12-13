package app

import "huabutv/backend/internal/drama"

const (
	DramaNextActionStart        = drama.NextActionStart
	DramaNextActionResume       = drama.NextActionResume
	DramaNextActionReleaseMedia = drama.NextActionReleaseMedia
	DramaNextActionReview       = drama.NextActionReview
	DramaNextActionEditFinal    = drama.NextActionEditFinal
	DramaNextActionRetryFailed  = drama.NextActionRetryFailed
	DramaNextActionWait         = drama.NextActionWait
	DramaNextActionComplete     = drama.NextActionComplete
	DramaNextActionBlocked      = drama.NextActionBlocked
)

func dramaNextAction(summary DramaSummary) DramaNextAction {
	inbox := make([]drama.NextActionInboxItem, 0, len(summary.Inbox))
	for _, item := range summary.Inbox {
		inbox = append(inbox, drama.NextActionInboxItem{
			Kind:          item.Kind,
			Severity:      item.Severity,
			Title:         item.Title,
			Detail:        item.Detail,
			EpisodeID:     item.EpisodeID,
			EpisodeNumber: item.EpisodeNumber,
			SegmentIndex:  item.SegmentIndex,
			Media:         item.Media,
		})
	}
	episodes := make([]drama.NextActionEpisode, 0, len(summary.Episodes))
	for _, ep := range summary.Episodes {
		episodes = append(episodes, drama.NextActionEpisode{
			ID:            ep.ID,
			Number:        ep.Number,
			Stage:         ep.Stage,
			AwaitingMedia: ep.AwaitingMedia,
		})
	}
	res := drama.ComputeNextAction(drama.NextActionSnapshot{
		ProductionStatus:  summary.Production.Status,
		PauseReason:       summary.Production.PauseReason,
		BudgetPauseReason: dramaBudgetPauseReason,
		CreditsReason:     dramaCreditsReason,
		InboxFailureCount: summary.InboxFailureCount,
		Inbox:             inbox,
		Episodes:          episodes,
		JobCounts:         summary.JobCounts,
	})
	return DramaNextAction{
		Action:               res.Action,
		Reason:               res.Reason,
		NextEpisodeID:        res.NextEpisodeID,
		NextEpisodeNumber:    res.NextEpisodeNumber,
		NextSegmentIndex:     res.NextSegmentIndex,
		RequiresConfirmation: res.RequiresConfirmation,
		RecoverableCount:     res.RecoverableCount,
		FailedCount:          res.FailedCount,
		AwaitingMediaCount:   res.AwaitingMediaCount,
	}
}

func dramaEpisodeByID(episodes []DramaEpisodeRow, id string) (DramaEpisodeRow, bool) {
	for _, episode := range episodes {
		if episode.ID == id {
			return episode, true
		}
	}
	return DramaEpisodeRow{}, false
}
