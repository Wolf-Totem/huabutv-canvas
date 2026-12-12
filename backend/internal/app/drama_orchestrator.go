package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"huabutv/backend/internal/model"
	"huabutv/backend/internal/repository"

	"gorm.io/gorm"
)

// 短剧调度核心循环：唤醒调度、作业同步、媒体恢复与失败结算。

// 短剧调度循环：每个运行中的项目按“同步任务结果 → 规划新工作 → 按优先级派发”推进。
// 所有状态都在数据库里，进程重启或多副本部署时由租约保证同一项目只被一个循环推进。

const (
	dramaTickInterval           = 3 * time.Second
	dramaLeaseTTL               = 2 * time.Minute
	dramaProjectsPerTick        = 20
	dramaEpisodeWindow          = 12
	dramaPlanBatchRunes         = 30000
	dramaPlanBatchChapters      = 12
	dramaBibleSampleRunes       = 40000
	dramaBudgetPauseReason      = "已达到预算上限，提高预算后可继续"
	dramaCreditsReason          = "积分不足，充值后点击继续制作"
	dramaPromptAutoRewriteLimit = 1
	dramaAttemptAutoRewrite     = "auto_rewrite"
)

var dramaWake = struct {
	once sync.Once
	ch   chan struct{}
}{}

func dramaWakeChannel() chan struct{} {
	dramaWake.once.Do(func() { dramaWake.ch = make(chan struct{}, 1) })
	return dramaWake.ch
}

func (s *Service) wakeDramaScheduler() {
	select {
	case dramaWakeChannel() <- struct{}{}:
	default:
	}
}

// wakeDramaAfterTask 在短剧任务进入终态后立即唤醒调度，回写结果和派发下一步不用等下一个轮询周期。
// 只看短剧提交的任务；分离式回查中的任务每 15 秒执行一次但仍未结束，不唤醒。
func (s *Service) wakeDramaAfterTask(taskID string, inputJSON string) {
	if !strings.Contains(inputJSON, `"drama_production"`) {
		return
	}
	task, err := s.repo.Task(taskID)
	if err != nil {
		return
	}
	switch task.Status {
	case model.TaskStatusSucceeded, model.TaskStatusFailed, model.TaskStatusCancelled:
		s.wakeDramaScheduler()
	}
}

func (s *Service) startDramaScheduler() {
	s.runWorkerLoop(func(ctx context.Context) {
		ticker := time.NewTicker(dramaTickInterval)
		defer ticker.Stop()
		for {
			s.tickDramaProductions(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-dramaWakeChannel():
			}
		}
	})
}

func (s *Service) tickDramaProductions(ctx context.Context) {
	if s.IsDraining() {
		return
	}
	s.finishDramaShotDeletions(ctx)
	productions, err := s.repo.RunningDramaProductions(dramaProjectsPerTick)
	if err != nil {
		slog.Warn("drama scheduler load failed", "error", err)
		return
	}
	for i := range productions {
		if ctx.Err() != nil {
			return
		}
		release, acquired, err := s.coordinator.Acquire(ctx, "drama:"+productions[i].ProjectID, 1, dramaLeaseTTL)
		if err != nil || !acquired {
			continue
		}
		if err := s.tickDrama(&productions[i]); err != nil {
			slog.Warn("drama tick failed", "project", productions[i].ProjectID, "error", err)
		}
		release()
	}
}

// dramaRun 是一次 tick 内的工作集，避免同一 tick 反复读库。
type dramaRun struct {
	s          *Service
	production *model.DramaProduction
	project    *model.Project
	settings   DramaSettings
	meta       dramaBibleMeta
	casts      []model.DramaCast
	castByID   map[string]*model.DramaCast
	active     map[string]bool
	// running 是各并发池（见 dramaDispatchPool）正在运行的作业数。
	running            map[string]int
	newJobs            []model.DramaJob
	pendingShotDeletes map[string]bool
	// imageSizes 缓存本轮调度中“期望画幅 → 模型尺寸参数”的换算，避免每张参考图重复读取能力合同。
	imageSizes map[string]dramaImageRequest
}

func dramaJobKey(kind, episodeID, shotID, castID string) string {
	if kind == model.DramaJobCompose {
		kind = model.DramaJobRender
	}
	return kind + "|" + episodeID + "|" + shotID + "|" + castID
}

func (s *Service) tickDrama(productionRow *model.DramaProduction) error {
	fresh, err := s.repo.DramaProduction(productionRow.ProjectID)
	if err != nil {
		return err
	}
	productionRow = fresh
	project, err := s.repo.ProjectForUser(productionRow.UserID, productionRow.ProjectID)
	if err != nil {
		return err
	}
	run := &dramaRun{s: s, production: productionRow, project: project, settings: parseDramaSettings(productionRow.SettingsJSON), meta: parseDramaBibleMeta(productionRow.BibleJSON)}
	run.pendingShotDeletes, err = s.repo.PendingDramaShotEpisodes(project.ID)
	if err != nil {
		return err
	}
	status := productionRow.Status
	if err := run.syncJobs(); err != nil {
		return err
	}
	allowGeneration := run.production.Status == model.DramaStatusRunning
	if allowGeneration {
		if err := run.loadCasts(); err != nil {
			return err
		}
		if err := run.plan(); err != nil {
			return err
		}
		now := time.Now()
		run.production.LastTickAt = &now
	}
	if err := s.repo.CreateDramaJobs(run.newJobs); err != nil {
		return err
	}
	if err := run.dispatch(allowGeneration); err != nil {
		return err
	}
	return s.repo.SaveDramaProductionProgress(run.production, status, run.production.Status != status)
}

func (r *dramaRun) loadCasts() error {
	if r.castByID != nil {
		return nil
	}
	casts, err := r.s.repo.DramaCasts(r.production.ProjectID)
	if err != nil {
		return err
	}
	r.casts = casts
	r.castByID = make(map[string]*model.DramaCast, len(casts))
	for i := range r.casts {
		r.castByID[r.casts[i].ID] = &r.casts[i]
	}
	return nil
}

// syncJobs 读取已派发任务的终态并写回业务对象。
func (r *dramaRun) syncJobs() error {
	jobs, err := r.s.repo.DramaJobsByStatus(r.project.ID, model.DramaJobQueued, model.DramaJobRunning, model.DramaJobFailed)
	if err != nil {
		return err
	}
	r.active = map[string]bool{}
	r.running = map[string]int{}
	for i := range jobs {
		job := &jobs[i]
		condenseHeld := false
		if job.Status == model.DramaJobFailed {
			// 暂停后掉出运行中列表的可恢复失败：拉回运行并重新排队下载/保存。
			if err := r.recoverFailedJobMedia(job); err != nil {
				var deferred *dramaSyncDeferred
				if !errors.As(err, &deferred) {
					return err
				}
				slog.Warn("drama recoverable job sync deferred", "project", r.project.ID, "job", job.ID, "error", deferred.err)
			}
		}
		if job.Status == model.DramaJobRunning {
			if err := r.syncRunningJob(job); err != nil {
				var deferred *dramaSyncDeferred
				if !errors.As(err, &deferred) {
					return err
				}
				// 任务或账单暂时读不到、或订单还没结算：本作业保持运行、下一轮再读，不按失败或 0 花费落账。
				// 不中断本轮，前面已回写的作业花费随本轮进度一起保存。等待结算与后台抽尾帧是正常过程，不记告警。
				var pending *dramaPendingBilling
				var tail *dramaPendingTail
				condenseHeld = errors.Is(deferred.err, errDramaCondensePaused)
				if !errors.As(deferred.err, &pending) && !errors.As(deferred.err, &tail) && !condenseHeld {
					slog.Warn("drama job sync deferred", "project", r.project.ID, "job", job.ID, "error", deferred.err)
				}
			}
		}
		if job.Status == model.DramaJobQueued || job.Status == model.DramaJobRunning {
			r.active[dramaJobKey(job.Kind, job.EpisodeID, job.ShotID, job.CastID)] = true
			if job.Status == model.DramaJobRunning && !condenseHeld {
				r.running[dramaDispatchPool(job.Kind)]++
			}
		}
	}
	return nil
}

// dramaTaskMediaRecoveryRetryable 表示失败任务仍有作品恢复检查点且未用尽自动重试窗口。
func (s *Service) dramaTaskMediaRecoveryRetryable(task *model.Task) bool {
	if task == nil || task.Status != model.TaskStatusFailed || strings.TrimSpace(task.MediaRecoveryJSON) == "" {
		return false
	}
	checkpoint, err := s.decodeMediaCheckpoint(task)
	if err != nil {
		return false
	}
	return checkpoint.Attempts < len(mediaRecoveryDelays) && time.Since(checkpoint.StartedAt) < 20*time.Minute
}

// recoverFailedJobMedia 把“上游已成功、本地保存失败”的作业重新置为运行并排队恢复下载。
func (r *dramaRun) recoverFailedJobMedia(job *model.DramaJob) error {
	if strings.TrimSpace(job.TaskID) == "" {
		return nil
	}
	task, err := r.s.repo.Task(job.TaskID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return &dramaSyncDeferred{err: err}
	}
	if !r.s.dramaTaskMediaRecoveryRetryable(task) {
		return nil
	}
	if err := r.s.repo.RequeueTaskMediaRecovery(task, task.MediaRecoveryJSON); err != nil {
		if errors.Is(err, repository.ErrTaskStateConflict) {
			return nil
		}
		return &dramaSyncDeferred{err: err}
	}
	job.Status, job.Error, job.FinishedAt = model.DramaJobRunning, "", nil
	if err := r.s.repo.SaveDramaJob(job); err != nil {
		return err
	}
	switch job.Kind {
	case model.DramaJobCastImage:
		_, _ = r.s.repo.UpdateDramaCastIf(job.CastID, []string{model.DramaMediaFailed}, map[string]any{"image_status": model.DramaMediaRunning})
	case model.DramaJobSegmentVideo:
		var payload dramaRevisionPayload
		_ = json.Unmarshal([]byte(job.PayloadJSON), &payload)
		_, _ = r.s.repo.UpdateDramaSegmentRevision(job.ShotID, payload.Revision, map[string]any{"video_status": model.DramaMediaRunning, "video_error": ""})
	}
	r.s.wakeTaskDispatcher()
	return nil
}

// dramaSyncDeferred 表示作业的任务或账单暂时读不到（如数据库繁忙），本轮跳过、下一轮重读。
type dramaSyncDeferred struct{ err error }

func (e *dramaSyncDeferred) Error() string { return e.err.Error() }

func (r *dramaRun) syncRunningJob(job *model.DramaJob) error {
	task, err := r.s.repo.Task(job.TaskID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.failJob(job, "任务记录丢失")
	}
	if err != nil {
		// 读库出错不等于任务丢失：已付费的生成结果可能还在，不能直接判失败。
		return &dramaSyncDeferred{err: err}
	}
	switch task.Status {
	case model.TaskStatusSucceeded:
		if err := r.settleTaskAttempt(job, task, ""); err != nil {
			return err
		}
		if reading, err := dramaJobSkillReading(job); err != nil {
			return err
		} else if reading != nil {
			return r.queueDramaSkillWriter(job, reading, task.ID)
		}
		if applyErr := r.applyJob(job, task); applyErr != nil {
			var deferred *dramaSyncDeferred
			if errors.As(applyErr, &deferred) {
				return applyErr
			}
			var next *dramaJobContinued
			if errors.As(applyErr, &next) {
				if job.TaskID == next.taskID {
					return nil
				}
				previousTaskID := job.TaskID
				job.TaskID, job.CostMicrocredits = next.taskID, 0
				return r.s.repo.BindDramaJobTask(job, model.DramaJobRunning, previousTaskID)
			}
			var issue *dramaResultIssue
			if errors.As(applyErr, &issue) {
				return r.failJob(job, issue.message)
			}
			var textIssue *dramaTextOutputIssue
			if errors.As(applyErr, &textIssue) {
				return r.resolveInvalidTextOutput(job, textIssue)
			}
			return r.failJob(job, "结果处理失败（保留原任务，重试不重复生成）："+applyErr.Error())
		}
		now := time.Now()
		job.Status, job.FinishedAt, job.Error = model.DramaJobSucceeded, &now, ""
		return r.s.repo.SaveDramaJob(job)
	case model.TaskStatusFailed, model.TaskStatusCancelled:
		// 上游已出结果、仅本地下载/保存失败：若仍有自动重试额度则重新排队恢复，
		// 不把设定/段标失败，也不因作品暂停而丢掉已付费结果。
		if task.Status == model.TaskStatusFailed && r.s.dramaTaskMediaRecoveryRetryable(task) {
			if err := r.s.repo.RequeueTaskMediaRecovery(task, task.MediaRecoveryJSON); err != nil {
				if !errors.Is(err, repository.ErrTaskStateConflict) {
					return &dramaSyncDeferred{err: err}
				}
			} else {
				r.s.wakeTaskDispatcher()
			}
			return nil
		}
		if err := r.settleTaskAttempt(job, task, firstNonEmpty(task.Error, "生成失败")); err != nil {
			return err
		}
		if retried, err := r.scheduleMediaRetry(job, task); err != nil || retried {
			return err
		}
		return r.failJob(job, firstNonEmpty(task.Error, "生成失败"))
	}
	return nil
}

// settleTaskAttempt 在应用结果前先落库本次任务的去重记录与作业花费，中断恢复时不会重复记账。
// 写入冲突（作业已被取消或重试）或数据库错误时本轮跳过该作业，下一轮重新读取，不中断其他作业。
func (r *dramaRun) settleTaskAttempt(job *model.DramaJob, task *model.Task, reason string) error {
	if dramaAttemptRecorded(job, task.ID) {
		return nil
	}
	cost, err := r.taskCost(task)
	if err != nil {
		return &dramaSyncDeferred{err: err}
	}
	previousAttempts := job.AttemptsJSON
	job.CostMicrocredits = cost
	recordDramaAttempt(job, task.ID, string(task.Status), reason, cost)
	// 先原子保存去重记录与作品花费，再处理结果；中断恢复只重做结果应用。
	if err := r.s.repo.RecordDramaJobCost(job, previousAttempts); err != nil {
		job.AttemptsJSON = previousAttempts
		return &dramaSyncDeferred{err: err}
	}
	r.production.SpentMicrocredits += cost
	return nil
}

// dramaResultIssue 是生成结果本身不合格（例如参考图画幅不符）：任务已成功结算，失败原因原样展示给用户。
type dramaResultIssue struct{ message string }

func (e *dramaResultIssue) Error() string { return e.message }

// dramaJobContinued 表示结果需要同一作业再跑一轮（例如段提示词超长时自动精简），taskID 是已提交的新任务。
type dramaJobContinued struct{ taskID string }

func (e *dramaJobContinued) Error() string { return "作业继续运行：" + e.taskID }

// dramaTextOutputIssue 表示文本模型已经返回结果，但分镜或段提示词需要重新生成。
// 这类错误只允许自动重写一次，额度、权限和模型能力错误仍进入待处理。
type dramaTextOutputIssue struct {
	message           string
	condenseExhausted bool
	timingConflict    bool
}

func (e *dramaTextOutputIssue) Error() string { return e.message }

func (r *dramaRun) resolveInvalidTextOutput(job *model.DramaJob, issue *dramaTextOutputIssue) error {
	var payload dramaRevisionPayload
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return err
	}
	next := *job
	retainScript := job.Kind == model.DramaJobScript && (payload.TimingFailed || issue.timingConflict)
	if retainScript {
		payload.TimingFailed = true
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		next.PayloadJSON = string(encoded)
	} else {
		next.TaskID = ""
	}
	if !retainScript && job.Attempt < dramaPromptAutoRewriteLimit && !issue.condenseExhausted {
		next.Status, next.Error, next.StartedAt, next.FinishedAt = model.DramaJobQueued, "", nil, nil
		next.Attempt++
		recordDramaAttempt(&next, "", dramaAttemptAutoRewrite, issue.message, 0)
	} else {
		now := time.Now()
		next.Status, next.Error, next.FinishedAt = model.DramaJobFailed, issue.message, &now
		if job.Attempt > 0 && !retainScript {
			next.Error = "自动重写后仍未通过：" + issue.message
		}
	}
	var err error
	if job.Kind == model.DramaJobScript {
		err = r.s.repo.WithDramaEpisodeRevision(job.ProjectID, job.EpisodeID, payload.Revision, func(repo *repository.Repository) error {
			if err := repo.BindDramaJobTask(&next, job.Status, job.TaskID); err != nil {
				return err
			}
			if next.Status == model.DramaJobFailed {
				_, err := repo.UpdateDramaEpisodeIfRevision(job.EpisodeID, payload.Revision, map[string]any{"error": truncateRunes(next.Error, 300)})
				return err
			}
			return nil
		})
	} else {
		err = r.s.repo.ResolveInvalidDramaPrompt(&next, job.TaskID, payload.Revision)
	}
	if errors.Is(err, repository.ErrDramaSegmentChanged) || errors.Is(err, repository.ErrDramaEpisodeRevisionConflict) {
		next = *job
		now := time.Now()
		next.Status, next.FinishedAt = model.DramaJobCanceled, &now
		err = r.s.repo.BindDramaJobTask(&next, job.Status, job.TaskID)
	}
	if err != nil {
		return &dramaSyncDeferred{err: err}
	}
	*job = next
	return nil
}

// taskCost 是任务实际扣费：已结算记实收（不含差额退回），已退回记 0。
// 订单还没结算时返回 dramaPendingBilling，由调用方推迟到下一轮；待人工核对（uncertain）或任务结束超过
// dramaBillingSettleGrace 仍未结算时按冻结额记，避免作业无限等待。读账单出错同样推迟，不按 0 记账。
func (r *dramaRun) taskCost(task *model.Task) (int64, error) {
	if task.BillingOrderID == "" {
		return 0, nil
	}
	order, err := r.s.repo.BillingOrder(task.BillingOrderID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	charged, held, settled := dramaOrderSpend(*order)
	if settled {
		return charged, nil
	}
	if order.Status != model.BillingStatusUncertain && time.Since(dramaTaskFinishedAt(task)) < dramaBillingSettleGrace {
		return 0, &dramaPendingBilling{orderID: order.ID}
	}
	return held, nil
}

// failJob 让失败落到具体镜头或设定上，进入“待处理”而不是卡住整条流水线。
func (r *dramaRun) failJob(job *model.DramaJob, reason string) error {
	previousStatus := job.Status
	now := time.Now()
	job.Status, job.FinishedAt, job.Error = model.DramaJobFailed, &now, truncateRunes(reason, 500)
	if err := r.s.repo.BindDramaJobTask(job, previousStatus, job.TaskID); err != nil {
		if errors.Is(err, repository.ErrDramaJobChanged) {
			return nil
		}
		return err
	}
	switch job.Kind {
	case model.DramaJobBible, model.DramaJobPlan:
		r.production.Status = model.DramaStatusPaused
		r.production.PauseReason = "作品改编失败：" + truncateRunes(reason, 200)
	case model.DramaJobCastImage:
		var payload dramaRevisionPayload
		if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
			return err
		}
		_, err := r.s.repo.UpdateDramaCastRevision(job.CastID, payload.Revision, map[string]any{"image_status": model.DramaMediaFailed})
		return err
	case model.DramaJobSegmentPrompt:
		var payload dramaRevisionPayload
		_ = json.Unmarshal([]byte(job.PayloadJSON), &payload)
		_, err := r.s.repo.UpdateDramaSegmentRevision(job.ShotID, payload.Revision, map[string]any{"prompt_status": model.DramaMediaFailed, "prompt_error": truncateRunes(reason, 300)})
		return err
	case model.DramaJobScript, model.DramaJobRender, model.DramaJobCompose:
		if episode, err := r.s.repo.DramaEpisode(r.project.ID, job.EpisodeID); err == nil {
			var payload dramaRenderRevision
			if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
				return err
			}
			if job.Kind == model.DramaJobCompose && (payload.Incomplete || episode.Stage != model.DramaEpisodeRender) {
				return nil
			}
			_, err = r.s.repo.UpdateDramaEpisodeIfRevision(episode.ID, payload.Revision, map[string]any{"error": truncateRunes(reason, 300)})
			return err
		}
	case model.DramaJobSegmentVideo:
		var payload dramaRevisionPayload
		_ = json.Unmarshal([]byte(job.PayloadJSON), &payload)
		_, err := r.s.repo.UpdateDramaSegmentRevision(job.ShotID, payload.Revision, map[string]any{"video_status": model.DramaMediaFailed, "video_error": truncateRunes(reason, 500)})
		return err
	}
	return nil
}

// recordDramaAttempt 追加一次提交记录；最多保留最近 20 次，供队列详情回看历次请求。
func recordDramaAttempt(job *model.DramaJob, taskID, status, reason string, cost int64) {
	var attempts []DramaJobAttempt
	_ = json.Unmarshal([]byte(job.AttemptsJSON), &attempts)
	if taskID != "" {
		for _, attempt := range attempts {
			if attempt.TaskID == taskID {
				return
			}
		}
	}
	attempts = append(attempts, DramaJobAttempt{TaskID: taskID, Status: status, Error: truncateRunes(reason, 500), CostMicrocredits: cost, At: time.Now().Format(time.RFC3339)})
	if len(attempts) > 20 {
		attempts = attempts[len(attempts)-20:]
	}
	encoded, _ := json.Marshal(attempts)
	job.AttemptsJSON = string(encoded)
}

func dramaAttemptRecorded(job *model.DramaJob, taskID string) bool {
	var attempts []DramaJobAttempt
	_ = json.Unmarshal([]byte(job.AttemptsJSON), &attempts)
	for _, a := range attempts {
		if a.TaskID == taskID {
			return true
		}
	}
	return false
}

func (r *dramaRun) enqueue(kind, episodeID, shotID, castID string, priority int, label string, payload any) bool {
	if r.active == nil {
		r.active = map[string]bool{}
	}
	key := dramaJobKey(kind, episodeID, shotID, castID)
	if r.active[key] {
		return false
	}
	r.active[key] = true
	now := time.Now()
	job := model.DramaJob{ID: newID(), ProjectID: r.project.ID, Status: model.DramaJobQueued, Kind: kind, EpisodeID: episodeID, ShotID: shotID, CastID: castID, Priority: priority, Label: truncateRunes(label, 200), CreatedAt: now, UpdatedAt: now}
	if payload != nil {
		encoded, _ := json.Marshal(payload)
		job.PayloadJSON = string(encoded)
	}
	r.newJobs = append(r.newJobs, job)
	return true
}
