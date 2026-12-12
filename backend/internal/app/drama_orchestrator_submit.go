package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"huabutv/backend/internal/model"
	"huabutv/backend/internal/production"
	"huabutv/backend/internal/repository"

	"gorm.io/gorm"
)

// 短剧调度任务提交：提示词组装、文本/生图/视频任务提交与账单落库。

// submit 在派发时构建任务请求；skip=true 表示目标已不再需要该工作。
func (r *dramaRun) submit(job *model.DramaJob) (*model.Task, bool, error) {
	reading, err := dramaJobSkillReading(job)
	if err != nil {
		return nil, false, err
	}
	if reading != nil {
		if err := setDramaJobSkillReading(job, nil); err != nil {
			return nil, false, err
		}
		if reading.PlanTaskID == "" {
			reading = nil
		}
	}
	switch job.Kind {
	case model.DramaJobBible:
		return r.submitBible(job, reading)
	case model.DramaJobPlan:
		return r.submitPlan(job, reading)
	case model.DramaJobScript:
		return r.submitScript(job, reading)
	case model.DramaJobCastImage:
		cast, err := r.s.repo.DramaCast(r.project.ID, job.CastID)
		if err != nil {
			return nil, false, err
		}
		job.PayloadJSON = encodeDramaRevision(cast.Revision)
		return r.submitCastImage(job)
	case model.DramaJobCastExtract:
		return r.submitCastExtract(job, reading)
	case model.DramaJobSegmentVideo:
		return r.submitSegmentVideo(job)
	case model.DramaJobSegmentPrompt:
		return r.submitSegmentPrompt(job, reading)
	}
	return nil, true, nil
}

// submitSegmentPrompt 让文本模型按镜头表把一个剧情段写成完整视频提示词。
func (r *dramaRun) submitSegmentPrompt(job *model.DramaJob, reading *dramaSkillReading) (*model.Task, bool, error) {
	segment, err := r.s.repo.DramaSegment(r.project.ID, job.ShotID)
	if err != nil {
		return nil, false, err
	}
	var payload dramaRevisionPayload
	if job.PayloadJSON != "" {
		if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
			return nil, false, err
		}
		if (job.Attempt > 0 || payload.Rewrite != nil || reading != nil) && payload.Revision != segment.Revision {
			return nil, true, nil
		}
		if payload.Revision != segment.Revision {
			payload.PreviousWork = nil
		}
	}
	payload.Revision = segment.Revision
	initial, _ := json.Marshal(payload)
	job.PayloadJSON = string(initial)
	if segment.PromptStatus != "" && !(payload.Rewrite != nil && segment.PromptStatus == model.DramaMediaQueued) && !(reading != nil && segment.PromptStatus == model.DramaMediaRunning) {
		return nil, true, nil
	}
	shots, err := r.s.repo.DramaShots(segment.EpisodeID)
	if err != nil {
		return nil, false, err
	}
	castByID := make(map[string]model.DramaCast, len(r.casts))
	for _, cast := range r.casts {
		castByID[cast.ID] = cast
	}
	rows, err := r.s.repo.DramaSegments(segment.EpisodeID)
	if err != nil {
		return nil, false, err
	}
	drafts := buildDramaSegmentDrafts(r.settings, r.meta, shots, castByID, rows)
	for position, draft := range drafts {
		if draft.view.Index != segment.SegmentIndex {
			continue
		}
		previous := ""
		if position > 0 && !draft.input.NewScene {
			priorShots := drafts[position-1].input.Shots
			previous = priorShots[len(priorShots)-1].ContinuityRecord()
		}
		profile, err := r.s.dramaVideoProfile(segmentVideoChoice(*segment, r.settings.Models.Video))
		if err != nil {
			return nil, false, err
		}
		if draft.view.DurationMs > int64(profile.maxSeconds())*1000 {
			return nil, false, errors.New("剧情段时长超过所选模型上限")
		}
		episode, err := r.s.repo.DramaEpisode(r.project.ID, segment.EpisodeID)
		if err != nil {
			return nil, false, err
		}
		draft.passthrough = episode.Passthrough
		seconds, err := draft.requestSeconds(r.settings, profile.Durations)
		if err != nil {
			return nil, false, err
		}
		draft.input.TrailingHandleMs = int64(seconds)*1000 - draft.view.DurationMs
		payload.ContentDurationMs = 0
		if draft.input.TrailingHandleMs > 0 {
			payload.ContentDurationMs = draft.view.DurationMs
		}
		preview := r.segmentPromptPreview(draft, segment, rows, castByID)
		draft.input = segmentPromptInputWithAvailableReferences(draft.input, preview)
		draft.input.GenerateAudio = preview.GenerateAudio
		draft.input.FirstFrame = !preview.TailFrameAsReference && (preview.FirstFramePending || preview.FirstFrameResourceID != "")
		draft.input.TailFrameAsReference = preview.TailFrameAsReference
		maxChars, err := segmentPromptBudget(profile, preview)
		if err != nil {
			return nil, false, err
		}
		// 文本模型数字数常常超出要求，写作目标比硬上限再留一成；硬上限在结果回写时校验。
		draft.input.MaxChars = maxChars * 9 / 10
		payload.Seconds, payload.MaxChars, payload.Condensed = seconds, maxChars, 0
		encoded, _ := json.Marshal(payload)
		job.PayloadJSON = string(encoded)
		modelChoice, skillRef := r.settings.Models.textFor(DramaStepPrompt), r.settings.PromptSkill
		if payload.Rewrite != nil {
			modelChoice, skillRef = payload.Rewrite.Prompt.Model, payload.Rewrite.Prompt.Skill
		}
		method, err := r.writingMethod(modelChoice, skillRef, DramaStepPrompt, "视频提示词", &profile, reading)
		if err != nil {
			return nil, false, err
		}
		video := segmentVideoChoice(*segment, r.settings.Models.Video)
		method.focus = fmt.Sprintf("《%s》第 %d 段，%d 秒，共 %d 镜，视频模型 %s，运镜动感 %d/10。%s", draft.input.Title, draft.input.Index+1, seconds, len(draft.input.Shots), firstNonEmpty(video.Label, video.ModelKey, video.LogicalModelID), draft.input.CameraMotion, production.SegmentSoundDirection(draft.input.GenerateAudio, draft.input.SoundMode))
		prompt := production.SegmentWriterPrompt(draft.input, previous, method.promptSkill())
		if job.Attempt > 0 {
			prompt += "\n上次输出为空或正文过短。请根据本段镜头和对白，重新输出完整可用的视频提示词正文。"
		}
		task, err := r.createWritingTask(job, method, prompt, production.SegmentWriterSystemPrompt())
		return task, false, err
	}
	return nil, true, nil
}

// dramaPromptCondenseAttempts 是段提示词超出视频模型上限时自动精简的次数上限。
const dramaPromptCondenseAttempts = 2

// dramaMinPromptBudget 是段提示词正文至少要有的字符数；参考图说明占掉太多时直接报错，不写一段注定被拒的提示词。
const dramaMinPromptBudget = 300

const dramaMaxSegmentPromptRunes = 12000

func (r *dramaRun) segmentPromptPreview(draft dramaSegmentDraft, segment *model.DramaSegment, rows []model.DramaSegment, casts map[string]model.DramaCast) DramaSegmentRequest {
	var previous *model.DramaSegment
	for i := range rows {
		if rows[i].ID == segment.ID && i > 0 && !r.settings.parallelVideo() {
			previous = &rows[i-1]
		}
	}
	// 预演失败（如画幅不符）不阻止撰写：提交视频时会报出同一原因，届时也会再核对一次字数。
	request, _, _, _ := r.s.prepareDramaSegment(r.settings, draft, *segment, previous, casts)
	return request
}

// segmentPromptInputWithAvailableReferences keeps the logical labels that will
// actually be sent with the video request. Other assets remain available as
// text context without giving the text model a reference number it cannot use.
func segmentPromptInputWithAvailableReferences(input production.SegmentPromptInput, request DramaSegmentRequest) production.SegmentPromptInput {
	sent := make(map[string]bool, len(request.References))
	for _, reference := range request.References {
		sent[reference.Label] = reference.Sent
	}
	input.References = slices.Clone(input.References)
	for index := range input.References {
		label := input.References[index].Label
		input.References[index].AttachmentOnly = request.ReferenceAttachmentsOnly && label != "" && sent[label]
		if !sent[label] || request.ReferenceAttachmentsOnly {
			input.References[index].Label = ""
		}
	}
	return input
}

// segmentPromptBudget 取制作台正文上限与模型扣除参考图说明后的可用字数中的较小值。
func segmentPromptBudget(profile dramaVideoProfile, request DramaSegmentRequest) (int, error) {
	if profile.PromptMaxChars <= 0 {
		return dramaMaxSegmentPromptRunes, nil
	}
	header := utf8.RuneCountInString(request.Header)
	budget := profile.PromptMaxChars - header - 2
	if budget < dramaMinPromptBudget {
		return 0, fmt.Errorf("开头的参考图说明占用 %d 个字符，所选视频模型的提示词上限只有 %d 个字符，放不下本段正文；请减少本段参考图，或换用提示词上限更大的视频模型", header, profile.PromptMaxChars)
	}
	return min(budget, dramaMaxSegmentPromptRunes), nil
}

func (r *dramaRun) applySegmentPrompt(job *model.DramaJob, task *model.Task) error {
	text, err := dramaTaskText(task)
	if err != nil {
		return &dramaTextOutputIssue{message: err.Error()}
	}
	prompt := production.CleanWrittenPrompt(text)
	if utf8.RuneCountInString(prompt) < 50 {
		return &dramaTextOutputIssue{message: "模型返回的视频提示词过短"}
	}
	var payload dramaRevisionPayload
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return err
	}
	if payload.MaxChars <= 0 || payload.MaxChars > dramaMaxSegmentPromptRunes {
		payload.MaxChars = dramaMaxSegmentPromptRunes
	}
	fields := map[string]any{"video_prompt": prompt, "prompt_seconds": payload.Seconds, "prompt_content_duration_ms": production.ConfirmedSegmentEditPoint(prompt, payload.ContentDurationMs)}
	if chars := utf8.RuneCountInString(prompt); chars > payload.MaxChars {
		if payload.Condensed < dramaPromptCondenseAttempts {
			return r.condenseSegmentPrompt(job, payload, prompt, chars)
		}
		// 自动精简后仍超长：保存这一版供手动精简，本段标记失败；不截断，也不提交注定被拒的视频。
		if _, err := r.s.repo.UpdateDramaSegmentRevision(job.ShotID, payload.Revision, fields); err != nil {
			return err
		}
		return &dramaTextOutputIssue{message: fmt.Sprintf("视频提示词 %d 个字符，自动精简 %d 次后仍超过本段上限 %d 个字符，请手动精简或重新撰写", chars, payload.Condensed, payload.MaxChars), condenseExhausted: true}
	}
	fields["prompt_status"], fields["prompt_error"] = model.DramaMediaReady, ""
	current, err := r.s.repo.DramaSegment(r.project.ID, job.ShotID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(current.VideoPromptOverride) != "" {
		fields["prompt_status"] = model.DramaPromptReview
		fields["prompt_error"] = "AI 新稿已生成，原手写内容仍保留。可采用 AI 版本，或核对后确认使用当前提示词。"
	} else {
		shots, err := r.s.repo.DramaShots(current.EpisodeID)
		if err != nil {
			return err
		}
		var segmentShots []production.SegmentShot
		for _, shot := range shots {
			if shot.SegmentIndex == current.SegmentIndex {
				segmentShots = append(segmentShots, production.SegmentShot{Speaker: shot.Speaker, Dialogue: shot.Dialogue})
			}
		}
		if issue := production.SegmentDialogueIssue(segmentShots, prompt); issue != "" {
			fields["prompt_status"] = model.DramaPromptConflict
			fields["prompt_error"] = issue + "。新稿已保留，请核对后保存，或重新撰写本段。"
		}
	}
	if payload.Rewrite == nil {
		_, err = r.s.repo.UpdateDramaSegmentRevision(job.ShotID, payload.Revision, fields)
		return err
	}
	return r.s.repo.ApplyDramaRewritePrompt(job.ProjectID, job.EpisodeID, job.ShotID, payload.Revision, fields)
}

// condenseSegmentPrompt 让文本模型把超长的段提示词精简到上限内。同一作业换成精简任务继续运行，
// 撰写状态保持“撰写中”，精简结果回写时按同一上限再校验一次。
func (r *dramaRun) condenseSegmentPrompt(job *model.DramaJob, payload dramaRevisionPayload, prompt string, chars int) error {
	segment, err := r.s.repo.DramaSegment(r.project.ID, job.ShotID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if segment.Revision != payload.Revision {
		// 撰写期间镜头或参考图已改，这一版作废，调度会按新素材重写。
		return nil
	}
	if r.production.Status != model.DramaStatusRunning && !job.RunWhilePaused {
		return &dramaSyncDeferred{err: errDramaCondensePaused}
	}
	// 计数随绑定一起落库；提交失败时恢复原值，不占用用户重试时的精简次数。
	previousPayload := job.PayloadJSON
	payload.Condensed++
	encoded, _ := json.Marshal(payload)
	job.PayloadJSON = string(encoded)
	modelChoice := r.settings.Models.textFor(DramaStepPrompt)
	if payload.Rewrite != nil {
		modelChoice = payload.Rewrite.Prompt.Model
	}
	task, err := r.createTaskWith(job, modelChoice, "text", "text", production.SegmentCondensePrompt(prompt, payload.MaxChars), r.textInput(job, production.SegmentCondenseSystemPrompt(), DramaStepPrompt))
	if err != nil {
		job.PayloadJSON = previousPayload
		if errors.Is(err, repository.ErrDramaJobChanged) {
			return &dramaSyncDeferred{err: err}
		}
		return &dramaResultIssue{message: fmt.Sprintf("视频提示词 %d 个字符，超过本段上限 %d 个字符，自动精简未能提交：%s", chars, payload.MaxChars, err.Error())}
	}
	return &dramaJobContinued{taskID: task.ID}
}

var errDramaCondensePaused = errors.New("提示词等待继续制作后精简")

func (r *dramaRun) metadata(job *model.DramaJob) map[string]any {
	return map[string]any{"source": "drama_production", "dramaJobId": job.ID, "domainProjectId": r.project.ID, "episodeId": job.EpisodeID, "shotId": job.ShotID}
}

func (r *dramaRun) createTaskWith(job *model.DramaJob, choice DramaModelChoice, capability string, operation string, prompt string, input map[string]any) (*model.Task, error) {
	if choice.Empty() {
		return nil, fmt.Errorf("没有可用的%s模型", map[string]string{"text": "文本", "image": "图片", "video": "视频"}[capability])
	}
	config, _ := input["config"].(map[string]any)
	if config == nil {
		config = map[string]any{}
	}
	if choice.ChannelID != "" {
		config["channelId"], config["model"], config["channelModelKey"] = choice.ChannelID, choice.ModelKey, choice.ModelKey
	}
	input["config"], input["mode"], input["prompt"] = config, capability, prompt
	req := CreateTaskRequest{ProjectID: r.project.ID, Type: "canvas_" + capability, Operation: operation, Prompt: prompt, LogicalModelID: choice.LogicalModelID, Model: choice.ModelKey, Input: input}
	task, err := r.s.submitDramaTask(r.project.UserID, req, job)
	// 准入只说“指定的模型不存在”；作品里可能选了多个模型，点名是哪一个、去哪里改。
	var modelErr *ModelError
	if errors.As(err, &modelErr) && modelErr.ErrorCode == ErrCodeInvalidModelSelection {
		return nil, dramaModelUnavailable(capability, choice, "不可用（"+modelErr.Error()+"）")
	}
	return task, err
}

// imageRequest 把某类参考图的期望画幅与分辨率换算到该类所用图片模型真正支持的尺寸；一轮调度内按模型、画幅与档位缓存。
func (r *dramaRun) imageRequest(kind string) dramaImageRequest {
	if r.imageSizes == nil {
		r.imageSizes = map[string]dramaImageRequest{}
	}
	choice, ratio, tier := r.settings.Models.imageFor(kind), r.castImageRatio(kind), r.settings.Assets.ResolutionFor(kind)
	key := dramaChoiceCacheKey(choice) + "|" + ratio + "|" + tier
	request, cached := r.imageSizes[key]
	if !cached {
		request = r.s.dramaImageRequestFor(choice, ratio, tier)
		r.imageSizes[key] = request
	}
	return request
}

func dramaChoiceCacheKey(choice DramaModelChoice) string {
	if choice.LogicalModelID != "" {
		return "l:" + choice.LogicalModelID
	}
	return "c:" + choice.ChannelID + ":" + choice.ModelKey
}

// castImageRatio 是设定参考图的期望画幅：场景与道具统一横版 16:9，角色按参考图方案。
func (r *dramaRun) castImageRatio(kind string) string {
	if kind == "character" {
		return r.settings.Assets.CharacterRatio
	}
	return production.AssetImageRatio
}

// textInput 让上游以流式返回：剧本与分镜这类长输出在非流式下要等全部写完才回第一个字节，
// 中转站前的网关（如 Cloudflare 约 100 秒无响应）会先断开并报 524；流式边写边回，连接一直有数据。
// 结果仍在流结束后整段写入任务结果，模型声明不支持流式时由执行层改走非流式。
func (r *dramaRun) textInput(job *model.DramaJob, systemPrompt string, step string) map[string]any {
	return map[string]any{
		"config":      map[string]any{"systemPrompt": systemPrompt},
		"textOptions": map[string]any{"stream": true, "thinkingLevel": r.settings.TextThinking.levelFor(step)},
		"metadata":    r.metadata(job),
	}
}

func (r *dramaRun) loadChapters(ids []string) ([]production.Chapter, error) {
	var units []model.ProjectUnit
	var err error
	if ids == nil {
		units, err = r.s.repo.DramaChapters(r.project.ID)
	} else {
		units, err = r.s.repo.DramaChaptersByIDs(r.project.ID, ids)
	}
	if err != nil {
		return nil, err
	}
	return dramaSourceChapters(units), nil
}

func dramaSourceChapters(units []model.ProjectUnit) []production.Chapter {
	chapters := make([]production.Chapter, 0, len(units))
	for _, unit := range units {
		chapters = append(chapters, production.Chapter{ID: unit.ID, Index: unit.Position + 1, Title: unit.Title, Text: unit.SourceText})
	}
	return chapters
}

func (r *dramaRun) submitBible(job *model.DramaJob, reading *dramaSkillReading) (*model.Task, bool, error) {
	chapters, err := r.loadChapters(nil)
	if err != nil {
		return nil, false, err
	}
	method, err := r.writingMethod(r.settings.Models.textFor(DramaStepBible), r.settings.BibleSkill, DramaStepBible, "资产提取", nil, reading)
	if err != nil {
		return nil, false, err
	}
	if len(chapters) > 0 {
		method.focus = fmt.Sprintf("从《%s》到《%s》共 %d 章提取角色、造型、道具与场景。作品画风《%s》。", chapters[0].Title, chapters[len(chapters)-1].Title, len(chapters), r.settings.StyleName)
	}
	prompt := production.BiblePrompt(r.project.Name, r.settings.Settings, chapters, dramaBibleSampleRunes, method.promptSkill())
	if notes := strings.TrimSpace(r.settings.WorldNotes); notes != "" {
		prompt = "【作者指定的作品世界锚卡】\n" + notes + "\n本卡优先于画风和推测。\n" + prompt
	}
	task, err := r.createWritingTask(job, method, prompt, production.BibleSystemPrompt())
	return task, false, err
}

func (r *dramaRun) bibleSummary() string {
	var b strings.Builder
	if direction := r.settings.worldDirection(r.meta); direction != "" {
		b.WriteString("世界锚卡：" + direction + "\n")
	}
	if r.meta.Logline != "" {
		b.WriteString("卖点：" + r.meta.Logline + "\n")
	}
	if r.meta.Tone != "" {
		b.WriteString("基调：" + r.meta.Tone + "\n")
	}
	b.WriteString(r.castSummary("character", 24, nil))
	return b.String()
}

func (r *dramaRun) castSummary(kind string, limit int, chapters []int) string {
	var b strings.Builder
	count := 0
	for _, cast := range r.casts {
		if cast.Kind != kind || cast.ParentID != "" || count >= limit {
			continue
		}
		count++
		aliases := decodeStringList(cast.AliasesJSON)
		line := "- " + cast.Name
		if len(aliases) > 0 {
			line += "（又称 " + strings.Join(aliases, "、") + "）"
		}
		if detail := firstNonEmpty(cast.Role, cast.Description); detail != "" {
			line += "：" + truncateRunes(detail, 60)
		}
		if cast.Appearance != "" && (kind != "character" || len(chapters) > 0) {
			line += " · 外观：" + truncateRunes(cast.Appearance, 100)
		}
		if kind == "character" && len(chapters) > 0 {
			if cast.VoiceInstructions != "" {
				line += " · 说话方式：" + truncateRunes(cast.VoiceInstructions, 100)
			}
			looks := dramaLooksForCharacter(r.casts, cast.ID)
			defaultLook := production.DefaultLook(dramaLookRanges(looks), chapters)
			for _, look := range looks {
				line += " · 造型：" + look.LookName
				if look.ID == defaultLook {
					line += "（本集默认）"
				}
			}
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func (r *dramaRun) submitPlan(job *model.DramaJob, reading *dramaSkillReading) (*model.Task, bool, error) {
	var payload dramaPlanPayload
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return nil, false, err
	}
	if payload.Start != r.production.PlanCursor {
		return nil, true, nil
	}
	chapters, err := r.loadChapters(nil)
	if err != nil {
		return nil, false, err
	}
	if payload.End > len(chapters) {
		payload.End = len(chapters)
	}
	next, err := r.s.repo.MaxDramaEpisodeNumber(r.project.ID)
	if err != nil {
		return nil, false, err
	}
	previous := ""
	if last, err := r.s.repo.LastDramaEpisode(r.project.ID); err == nil && last != nil {
		previous = last.Cliffhanger
	}
	method, err := r.writingMethod(r.settings.Models.textFor(DramaStepPlan), r.settings.PlanSkill, DramaStepPlan, "分集规划", nil, reading)
	if err != nil {
		return nil, false, err
	}
	prompt := production.PlanPrompt(r.project.Name, r.settings.Settings, r.bibleSummary(), chapters[payload.Start:payload.End], next+1, previous, method.promptSkill())
	method.focus = fmt.Sprintf("为第 %d 至 %d 章规划分集，下一集编号 %d，目标单集 %d 秒。上集悬念：%s", payload.Start+1, payload.End, next+1, r.settings.EpisodeSeconds, dramaSkillExcerpt(previous))
	if payload.InvalidOutput != "" {
		prompt += "\n【上一版分集需要纠正】\n" + payload.InvalidOutput + "\n请按本批原文纠正取材范围，并为有意回看的内容交代用途。"
		payload.InvalidOutput = ""
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, false, err
		}
		method.writerPayload = string(encoded)
	}
	task, err := r.createWritingTask(job, method, prompt, production.PlanSystemPrompt())
	return task, false, err
}

func (r *dramaRun) submitScript(job *model.DramaJob, reading *dramaSkillReading) (*model.Task, bool, error) {
	episode, err := r.s.repo.DramaEpisode(r.project.ID, job.EpisodeID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, true, nil
		}
		return nil, false, err
	}
	if episode.Stage != model.DramaEpisodeScript {
		return nil, true, nil
	}
	var payload dramaRevisionPayload
	if job.PayloadJSON != "" {
		if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
			return nil, false, err
		}
	}
	modelChoice, skillRef := r.settings.Models.textFor(DramaStepScript), r.settings.ScriptSkill
	if payload.Rewrite != nil {
		if payload.Revision != episode.Revision || !episode.RewriteReviewRequired {
			return nil, true, nil
		}
		modelChoice, skillRef = payload.Rewrite.Script.Model, payload.Rewrite.Script.Skill
	} else {
		if episode.RewriteReviewRequired || (reading != nil && payload.Revision != episode.Revision) {
			return nil, true, nil
		}
		payload.Revision = episode.Revision
	}
	if production.NormalizeSourceFormat(episode.SourceFormat) == production.SourceNovel {
		payload.NovelDialogueMode = r.settings.NovelDialogueMode
	} else {
		payload.NovelDialogueMode = ""
	}
	encodedPayload, err := json.Marshal(payload)
	if err != nil {
		return nil, false, err
	}
	job.PayloadJSON = string(encodedPayload)
	chapters, err := r.loadEpisodeSources(episode)
	if err != nil {
		return nil, false, err
	}
	profile, err := r.s.dramaVideoProfile(r.settings.Models.Video)
	if err != nil {
		return nil, false, err
	}
	method, err := r.writingMethod(modelChoice, skillRef, DramaStepScript, "分镜拆分", &profile, reading)
	if err != nil {
		return nil, false, err
	}
	method.focus = fmt.Sprintf("第 %d 集《%s》，目标 %d 秒，素材 %s，小说对白模式 %s，镜头节奏 %s、运镜动感 %d/10。%s", episode.Number, episode.Title, r.settings.EpisodeSeconds, episode.SourceFormat, payload.NovelDialogueMode, r.settings.Storyboard.Pacing, r.settings.Storyboard.CameraMotion, dramaSkillExcerpt(episode.Synopsis))
	chapterNumbers := make([]int, 0, len(chapters))
	for _, chapter := range chapters {
		chapterNumbers = append(chapterNumbers, chapter.Index)
	}
	prompt := production.ScriptPrompt(production.ScriptContext{
		Segment: r.settings.Storyboard.SegmentLimits(profile.Durations), VideoDurations: profile.Durations,
		Title: r.project.Name, Settings: r.settings.Settings, VisualRules: r.meta.VisualRules, WorldDirection: r.settings.worldDirection(r.meta),
		EpisodeNumber: episode.Number, EpisodeTitle: episode.Title, Synopsis: episode.Synopsis, Hook: episode.Hook, Cliffhanger: episode.Cliffhanger,
		CastSummary: r.castSummary("character", 30, chapterNumbers), PropSummary: r.castSummary("prop", 20, nil), SceneSummary: r.castSummary("scene", 20, nil), SourceChapters: chapters,
		SourceFormat: episode.SourceFormat, Skill: method.promptSkill(),
	})
	if job.Attempt > 0 {
		var attempts []DramaJobAttempt
		if err := json.Unmarshal([]byte(job.AttemptsJSON), &attempts); err != nil {
			return nil, false, err
		}
		for _, attempt := range slices.Backward(attempts) {
			if attempt.Status == dramaAttemptAutoRewrite {
				prompt += "\n【上一版分镜需要纠正】\n" + attempt.Error + "\n请重新依据原文和本集大纲编排，遵守本次素材与对白规则，同时满足整集预算和视频模型的段时长。"
				break
			}
		}
	}
	task, err := r.createWritingTask(job, method, prompt, production.ScriptSystemPrompt(episode.SourceFormat, payload.NovelDialogueMode))
	return task, false, err
}

func (r *dramaRun) submitCastImage(job *model.DramaJob) (*model.Task, bool, error) {
	cast, err := r.s.repo.DramaCast(r.project.ID, job.CastID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, true, nil
		}
		return nil, false, err
	}
	// 槽位处于 running 可能是本工作的上一轮尝试，只有已就绪、已失败（终态）或锁定时才不再需要。
	if cast.Locked || cast.ImageStatus == model.DramaMediaReady || cast.ImageStatus == model.DramaMediaFailed {
		return nil, true, nil
	}
	if job.AutoRetry > 0 {
		var submitted dramaRevisionPayload
		if err := json.Unmarshal([]byte(job.PayloadJSON), &submitted); err != nil {
			return nil, false, err
		}
		if submitted.Revision != cast.Revision {
			return nil, true, nil
		}
	}
	if !dramaCastHasImageBrief(*cast) {
		// 没有外貌或外形描述时不凭名字和画风编造参考图，等补全后再生成。
		if cast.ImageStatus == model.DramaMediaQueued {
			if _, err := r.s.repo.UpdateDramaCastIf(cast.ID, []string{model.DramaMediaQueued}, map[string]any{"image_status": ""}); err != nil {
				return nil, false, err
			}
		}
		return nil, true, nil
	}
	assets := r.settings.Assets
	// 造型以所属角色参考图识别身份，年龄、体态和服装按本次造型，仍使用作品的参考图方案。
	var baseImage *model.DramaCast
	operation := "text_to_image"
	if cast.ParentID != "" {
		base, baseErr := r.s.repo.DramaCast(r.project.ID, cast.ParentID)
		if baseErr != nil {
			return nil, false, baseErr
		}
		// 底图还没生成：等角色本体参考图就绪后再排造型，保证同一张脸。
		if base.ImageStatus != model.DramaMediaReady || base.ImageResourceID == "" {
			return nil, true, nil
		}
		baseImage = base
		operation = "image_to_image"
	}
	prompt := buildDramaCastImagePrompt(r.settings, r.meta, *cast)
	// 资产参考图统一横版 16:9，与作品画幅无关：场景要容纳完整空间，道具要留足展示余量。
	// 角色按参考图方案的画幅（内置方案均为 16:9，自定义方案可改）。画幅通过尺寸参数约束，
	// 不只靠提示词；模型给不出接近的尺寸时直接失败并说明原因，不退回模型默认的方图。
	ratio := r.castImageRatio(cast.Kind)
	request := r.imageRequest(cast.Kind)
	if request.Issue != "" {
		return nil, false, errors.New(request.Issue)
	}
	metadata := r.metadata(job)
	metadata["assetMode"], metadata["assetRatio"] = assets.Mode, ratio
	if assets.SourceSkillID != "" {
		metadata["assetSourceSkillId"], metadata["assetSourcePath"] = assets.SourceSkillID, assets.SourcePath
	}
	config := map[string]any{"count": "1"}
	request.apply(config)
	input := map[string]any{"config": config, "metadata": metadata}
	if baseImage != nil {
		ref, refErr := r.s.dramaResourceReference(baseImage.ImageResourceID, "参考图1", "reference_image")
		if refErr != nil {
			return nil, false, refErr
		}
		input["referenceImages"] = []any{ref}
	}
	task, err := r.createTaskWith(job, r.settings.Models.imageFor(cast.Kind), "image", operation, prompt, input)
	return task, false, err
}

func dramaScriptTiming(settings DramaSettings, shots []production.ScriptShot, sourceFormat string, imported bool, profile dramaVideoProfile) ([]int64, []production.Segment, error) {
	format := production.NormalizeSourceFormat(sourceFormat)
	if !imported && format == production.SourceNovel {
		return settings.Storyboard.PlanEpisodeTiming(shots, settings.EpisodeSeconds, profile.Durations)
	}
	return settings.Storyboard.PlanWrittenTiming(shots, imported || format == production.SourceStoryboard, profile.Durations)
}

func dramaRenderSize(aspect string) (int, int) {
	switch aspect {
	case "16:9":
		return 1920, 1080
	case "1:1":
		return 1080, 1080
	case "3:4":
		return 1080, 1440
	case "4:3":
		return 1440, 1080
	}
	return 1080, 1920
}

func (s *Service) submitDramaTask(userID string, req CreateTaskRequest, job *model.DramaJob) (*model.Task, error) {
	if s.dramaTaskHook != nil {
		return s.dramaTaskHook(userID, req, nil)
	}
	prepare := &creationTaskPreparation{}
	req.creationPrepare = prepare
	task, err := s.CreateTask(userID, req)
	if err != nil {
		return nil, err
	}
	var input map[string]any
	if err := json.Unmarshal([]byte(task.InputJSON), &input); err != nil {
		return nil, err
	}
	if err := s.protectTaskSecrets(input); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	task.InputJSON = string(encoded)
	return s.persistDramaTask(job, task, prepare.Order)
}

func (s *Service) persistDramaTask(job *model.DramaJob, task *model.Task, order *model.BillingOrder) (*model.Task, error) {
	policy, err := s.RuntimePolicy()
	if err != nil {
		return nil, err
	}
	if order != nil {
		task.BillingOrderID = order.ID
	}
	// 任务与计费预留、作业绑定在同一事务中提交，提交前不会唤醒 dispatcher。绑定只在作业仍是派发前
	// 读到的状态时生效；期间被取消或重试则整笔回滚，不留下已扣费却没人认领的任务。
	s.storageMu.Lock()
	err = s.repo.Transaction(func(repo *repository.Repository) error {
		if !job.RunWhilePaused {
			status, err := repo.DramaProductionStatusForUpdate(job.ProjectID)
			if err != nil {
				return err
			}
			if status != model.DramaStatusRunning {
				return repository.ErrDramaJobChanged
			}
		}
		if err := createTaskWithStorageQuotaRepository(repo, task, order, policy); err != nil {
			return err
		}
		return bindDramaRunningTask(repo, job, task.ID)
	})
	s.storageMu.Unlock()
	if errors.Is(err, repository.ErrActiveTaskLimit) {
		return nil, BadAuthRequest(fmt.Sprintf("同时排队或运行的任务最多 %d 个，请等待已有任务完成", policy.Task.ActiveTaskLimit))
	}
	if errors.Is(err, repository.ErrInsufficientCredits) {
		return nil, BadAuthRequest("积分不足，请先使用兑换码充值")
	}
	if errors.Is(err, repository.ErrLogicalModelUnavailable) {
		return nil, BadAuthRequest("所选模型已停用、归档或配置已更新，请重新选择")
	}
	if err != nil {
		return nil, err
	}
	s.recordActivity(task.UserID, "task", 1)
	_ = s.log(task.UserID, task.ID, "info", "短剧任务已进入队列并绑定作业", "")
	s.wakeTaskDispatcher()
	return taskForOutput(*task), nil
}
