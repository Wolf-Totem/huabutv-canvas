package drama

import "huabutv/backend/internal/model"

const (
	NextActionStart        = "start"
	NextActionResume       = "resume"
	NextActionReleaseMedia = "release_media"
	NextActionReview       = "review"
	NextActionEditFinal    = "edit_final"
	NextActionRetryFailed  = "retry_failed"
	NextActionWait         = "wait"
	NextActionComplete     = "complete"
	NextActionBlocked      = "blocked"
)

// NextActionSnapshot 描述计算短剧下一步推荐动作所需的纯业务快照。
type NextActionSnapshot struct {
	ProductionStatus  string
	PauseReason       string
	BudgetPauseReason string
	CreditsReason     string
	InboxFailureCount int
	Inbox             []NextActionInboxItem
	Episodes          []NextActionEpisode
	JobCounts         map[string]int64
}

// NextActionEpisode 是下一步动作判断用到的分集最小投影。
type NextActionEpisode struct {
	ID            string
	Number        int
	Stage         string
	AwaitingMedia bool
}

// NextActionInboxItem 是下一步动作判断用到的待办项最小投影。
type NextActionInboxItem struct {
	Kind          string
	Severity      string
	Title         string
	Detail        string
	EpisodeID     string
	EpisodeNumber int
	SegmentIndex  int
	Media         string
}

// NextActionResult 描述短剧工作台计算出的下一步动作建议。
type NextActionResult struct {
	Action               string
	Reason               string
	NextEpisodeID        string
	NextEpisodeNumber    int
	NextSegmentIndex     *int
	RequiresConfirmation bool
	RecoverableCount     int
	FailedCount          int
	AwaitingMediaCount   int
}

// ComputeNextAction 根据短剧当前状态、失败待办、审批项、媒资释放与剪辑阶段计算唯一推荐动作。
func ComputeNextAction(snapshot NextActionSnapshot) NextActionResult {
	awaiting := 0
	for _, episode := range snapshot.Episodes {
		if episode.AwaitingMedia {
			awaiting++
		}
	}
	action := NextActionResult{
		Action:             NextActionWait,
		Reason:             "正在准备下一步",
		FailedCount:        snapshot.InboxFailureCount,
		AwaitingMediaCount: awaiting,
		RecoverableCount:   snapshot.InboxFailureCount,
	}

	if snapshot.ProductionStatus == model.DramaStatusDraft {
		action.Action = NextActionStart
		action.Reason = "准备开始生成剧本与分镜"
		action.RecoverableCount = 0
		return action
	}

	if snapshot.ProductionStatus == model.DramaStatusPaused && snapshot.PauseReason == snapshot.BudgetPauseReason && snapshot.BudgetPauseReason != "" {
		action.Action = NextActionBlocked
		action.Reason = snapshot.PauseReason
		action.RecoverableCount = 0
		return action
	}

	if snapshot.ProductionStatus == model.DramaStatusPaused && (snapshot.PauseReason == "" || (snapshot.CreditsReason != "" && snapshot.PauseReason == snapshot.CreditsReason)) {
		action.Action = NextActionResume
		action.Reason = firstNonEmpty(snapshot.PauseReason, "制作已暂停，继续后会从当前进度接着制作")
		action.RecoverableCount = 0
		return action
	}

	if action.FailedCount > 0 || (snapshot.ProductionStatus == model.DramaStatusPaused && snapshot.PauseReason != "") {
		action.Action = NextActionRetryFailed
		action.Reason = snapshot.PauseReason
		if action.Reason == "" {
			for _, item := range snapshot.Inbox {
				if item.Severity == "error" {
					action.Reason = item.Title + " · " + item.Detail
					break
				}
			}
		}
		if action.Reason == "" {
			action.Reason = "重试后从当前进度继续"
		}
		return action
	}

	for _, item := range snapshot.Inbox {
		if item.Kind == "review" {
			action.Action = NextActionReview
			action.Reason = item.Detail
			action.RequiresConfirmation = true
			action.NextEpisodeID = item.EpisodeID
			action.NextEpisodeNumber = item.EpisodeNumber
			if item.Media == "prompt" {
				seg := item.SegmentIndex
				action.NextSegmentIndex = &seg
			}
			if action.NextEpisodeID != "" {
				for _, episode := range snapshot.Episodes {
					if episode.ID == action.NextEpisodeID {
						action.NextEpisodeNumber = episode.Number
						break
					}
				}
			}
			return action
		}
	}

	if action.AwaitingMediaCount > 0 {
		action.Action = NextActionReleaseMedia
		action.Reason = "确认后可开始生成提示词已就绪的段"
		action.RequiresConfirmation = true
		for _, episode := range snapshot.Episodes {
			if episode.AwaitingMedia {
				action.NextEpisodeID = episode.ID
				action.NextEpisodeNumber = episode.Number
				break
			}
		}
		return action
	}

	for _, episode := range snapshot.Episodes {
		if episode.Stage == model.DramaEpisodeRender {
			action.Action = NextActionEditFinal
			action.Reason = "段视频已就绪，可在本机剪辑并保存本集成片"
			action.NextEpisodeID = episode.ID
			action.NextEpisodeNumber = episode.Number
			return action
		}
	}

	if snapshot.ProductionStatus == model.DramaStatusCompleted {
		action.Action = NextActionComplete
		action.Reason = "全部集已完成"
		action.RecoverableCount = 0
		return action
	}

	activeJobs := snapshot.JobCounts[model.DramaJobQueued] + snapshot.JobCounts[model.DramaJobRunning]
	if activeJobs > 0 {
		action.Action = NextActionWait
		action.Reason = "正在处理任务，完成后会自动继续"
		action.RecoverableCount = 0
		return action
	}

	action.RecoverableCount = 0
	return action
}
