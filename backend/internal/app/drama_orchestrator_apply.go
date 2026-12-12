package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"huabutv/backend/internal/model"
	"huabutv/backend/internal/production"
	"huabutv/backend/internal/repository"

	"gorm.io/gorm"
)

// 短剧调度结果回写：世界观设定、分集大纲、脚本分镜、角色图与成片入库。

func (r *dramaRun) applyJob(job *model.DramaJob, task *model.Task) error {
	switch job.Kind {
	case model.DramaJobBible:
		return r.applyBible(task)
	case model.DramaJobPlan:
		return r.applyPlan(job, task)
	case model.DramaJobScript:
		return r.applyScript(job, task)
	case model.DramaJobCastImage:
		return r.applyCastImage(job, task)
	case model.DramaJobCastExtract:
		return r.applyCastExtract(job, task)
	case model.DramaJobSegmentVideo:
		return r.applySegmentVideo(job, task)
	case model.DramaJobRender, model.DramaJobCompose:
		return r.applyRender(job, task)
	case model.DramaJobSegmentPrompt:
		return r.applySegmentPrompt(job, task)
	}
	return nil
}

func dramaTaskText(task *model.Task) (string, error) {
	var result struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(task.ResultJSON), &result); err != nil || strings.TrimSpace(result.Text) == "" {
		return "", errors.New("模型没有返回文本结果")
	}
	return result.Text, nil
}

func (r *dramaRun) applyBible(task *model.Task) error {
	text, err := dramaTaskText(task)
	if err != nil {
		return err
	}
	bible, err := production.ParseBible(text)
	if err != nil {
		return fmt.Errorf("作品圣经解析失败：%w", err)
	}
	existing, err := r.s.repo.DramaCasts(r.project.ID)
	if err != nil {
		return err
	}
	// 提前手动创建或跨季导入的设定不能阻止本季提取其余素材；同类型同名只补缺失项。
	// 重名角色存在歧义时保留现状，不把模型提取的造型挂到任意一条角色上。
	byName := map[string][]model.DramaCast{}
	lookNames, lookCounts := map[string]map[string]bool{}, map[string]int{}
	positions := map[string]int{}
	for _, cast := range existing {
		if cast.ParentID == "" {
			key := cast.Kind + "|" + production.NormalizeName(cast.Name)
			byName[key] = append(byName[key], cast)
			positions[cast.Kind] = max(positions[cast.Kind], cast.Position+1)
		} else {
			if lookNames[cast.ParentID] == nil {
				lookNames[cast.ParentID] = map[string]bool{}
			}
			lookNames[cast.ParentID][production.NormalizeName(cast.LookName)] = true
			lookCounts[cast.ParentID]++
		}
	}
	now := time.Now()
	casts := make([]model.DramaCast, 0, len(bible.Characters)+len(bible.Props)+len(bible.Scenes))
	addBase := func(cast model.DramaCast) model.DramaCast {
		cast.Position = positions[cast.Kind]
		positions[cast.Kind]++
		casts = append(casts, cast)
		key := cast.Kind + "|" + production.NormalizeName(cast.Name)
		byName[key] = append(byName[key], cast)
		return cast
	}
	for index, character := range bible.Characters {
		name := truncateRunes(character.Name, 60)
		matches := byName["character|"+production.NormalizeName(name)]
		if len(matches) > 1 {
			continue
		}
		var base model.DramaCast
		if len(matches) == 1 {
			base = matches[0]
		} else {
			base = addBase(model.DramaCast{ID: newID(), ProjectID: r.project.ID, Kind: "character", Name: name, AliasesJSON: encodeStringList(character.Aliases), Role: truncateRunes(character.Role, 60), Description: truncateRunes(character.Description, 1000), Appearance: truncateRunes(dramaCharacterAppearance(character), 1000), VoiceInstructions: truncateRunes(dramaCharacterVoice(character), 500), Importance: len(bible.Characters) - index, CreatedAt: now, UpdatedAt: now})
		}
		if lookNames[base.ID] == nil {
			lookNames[base.ID] = map[string]bool{}
		}
		for _, look := range character.Looks {
			key := production.NormalizeName(look.Name)
			if lookNames[base.ID][key] || lookCounts[base.ID] >= production.MaxCharacterLooks {
				continue
			}
			lookCounts[base.ID]++
			lookNames[base.ID][key] = true
			casts = append(casts, model.DramaCast{ID: newID(), ProjectID: r.project.ID, Kind: "character", ParentID: base.ID, Name: base.Name, LookName: truncateRunes(look.Name, 60), Appearance: truncateRunes(look.Appearance, 1000), LookFromChapter: int(look.FromChapter), LookToChapter: int(look.ToChapter), Position: base.Position*100 + lookCounts[base.ID], CreatedAt: now, UpdatedAt: now})
		}
	}
	for _, prop := range bible.Props {
		name := truncateRunes(prop.Name, 60)
		if len(byName["prop|"+production.NormalizeName(name)]) == 0 {
			addBase(model.DramaCast{ID: newID(), ProjectID: r.project.ID, Kind: "prop", Name: name, AliasesJSON: "[]", Description: truncateRunes(prop.Description, 1000), Appearance: truncateRunes(prop.Appearance, 1000), CreatedAt: now, UpdatedAt: now})
		}
	}
	for _, scene := range bible.Scenes {
		name := truncateRunes(scene.Name, 60)
		if len(byName["scene|"+production.NormalizeName(name)]) == 0 {
			addBase(model.DramaCast{ID: newID(), ProjectID: r.project.ID, Kind: "scene", Name: name, AliasesJSON: "[]", Description: truncateRunes(scene.Description, 1000), Appearance: truncateRunes(scene.Appearance, 1000), CreatedAt: now, UpdatedAt: now})
		}
	}
	if err := r.s.repo.CreateDramaCasts(casts); err != nil {
		return err
	}
	meta, _ := json.Marshal(dramaBibleMeta{WorldAnchor: bible.WorldAnchor, Logline: bible.Logline, Tone: bible.Tone, VisualRules: bible.VisualRules})
	r.production.BibleJSON = string(meta)
	r.meta = parseDramaBibleMeta(string(meta))
	r.production.Stage = model.DramaStageProduce
	return nil
}

func nonEmpty(values ...string) []string {
	result := []string{}
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			result = append(result, strings.TrimSpace(value))
		}
	}
	return result
}

func (r *dramaRun) applyPlan(job *model.DramaJob, task *model.Task) error {
	var payload dramaPlanPayload
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return err
	}
	if payload.Start != r.production.PlanCursor {
		// 游标已被其他回写推进，本次结果作废。
		return nil
	}
	text, err := dramaTaskText(task)
	if err != nil {
		return err
	}
	chapters, err := r.s.repo.DramaChapterSummaries(r.project.ID)
	if err != nil {
		return err
	}
	if payload.End > len(chapters) {
		payload.End = len(chapters)
	}
	batchIDs := make([]string, 0, payload.End-payload.Start)
	for _, chapter := range chapters[payload.Start:payload.End] {
		batchIDs = append(batchIDs, chapter.ID)
	}
	batch, err := r.loadChapters(batchIDs)
	if err != nil {
		return err
	}
	chapterIDs := make(map[int]string, len(batch))
	for _, chapter := range batch {
		chapterIDs[chapter.Index] = chapter.ID
	}
	planned, err := production.ParsePlan(text, batch)
	if err != nil {
		payload.InvalidOutput = truncateRunes(err.Error(), 400)
		encoded, encodeErr := json.Marshal(payload)
		if encodeErr != nil {
			return encodeErr
		}
		job.PayloadJSON = string(encoded)
		return &dramaResultIssue{message: "分集规划未通过，请核对原文后重试分集：" + payload.InvalidOutput}
	}
	next, err := r.s.repo.MaxDramaEpisodeNumber(r.project.ID)
	if err != nil {
		return err
	}
	now := time.Now()
	episodes := make([]model.DramaEpisode, 0, len(planned))
	for _, item := range planned {
		next++
		ids := make([]string, 0, len(item.Chapters))
		for _, index := range item.Chapters {
			ids = append(ids, chapterIDs[index])
		}
		episode := model.DramaEpisode{ID: newID(), ProjectID: r.project.ID, Number: next, Title: truncateRunes(item.Title, 60), Synopsis: truncateRunes(item.Synopsis, 1000), Hook: truncateRunes(item.Hook, 300), Cliffhanger: truncateRunes(item.Cliffhanger, 300), ChapterIDsJSON: encodeStringList(ids), SourceFormat: model.DramaSourceNovel, Stage: model.DramaEpisodeQueued, Revision: 1, CreatedAt: now, UpdatedAt: now}
		if len(item.SourceWindows) > 0 {
			byID := make(map[string]production.SourceWindow, len(item.SourceWindows))
			for number, window := range item.SourceWindows {
				byID[chapterIDs[number]] = window
			}
			encoded, err := json.Marshal(byID)
			if err != nil {
				return err
			}
			episode.SourceWindowsJSON = string(encoded)
		}
		episodes = append(episodes, episode)
	}
	expected := r.production.PlanCursor
	r.production.PlanCursor = payload.End
	r.production.PlanDone = payload.End >= len(chapters)
	return r.s.repo.AppendDramaEpisodes(r.production, episodes, expected)
}

// groupRemainingChapters 把尚未分集的章节按“每 N 章一集”直接建集，写入与模型规划同一游标 CAS。
func (r *dramaRun) groupRemainingChapters(chapters []model.ProjectUnit) error {
	next, err := r.s.repo.MaxDramaEpisodeNumber(r.project.ID)
	if err != nil {
		return err
	}
	episodes, err := groupDramaChapterEpisodes(r.project.ID, next+1, chapters[r.production.PlanCursor:], r.settings.ChaptersPerEpisode, model.DramaSourceNovel, time.Now())
	if err != nil {
		r.production.Status, r.production.PauseReason = model.DramaStatusPaused, "分集失败："+err.Error()
		return nil
	}
	expected := r.production.PlanCursor
	r.production.PlanCursor, r.production.PlanDone = len(chapters), true
	return r.s.repo.AppendDramaEpisodes(r.production, episodes, expected)
}

func (r *dramaRun) applyScript(job *model.DramaJob, task *model.Task) error {
	text, err := dramaTaskText(task)
	if err != nil {
		return err
	}
	scripted, err := production.ParseScript(text)
	if err != nil {
		return fmt.Errorf("分镜脚本解析失败：%w", err)
	}
	episode, err := r.s.repo.DramaEpisode(r.project.ID, job.EpisodeID)
	if err != nil {
		return err
	}
	var payload dramaRevisionPayload
	_ = json.Unmarshal([]byte(job.PayloadJSON), &payload)
	if episode.Stage != model.DramaEpisodeScript || episode.Revision != payload.Revision {
		return nil
	}
	if payload.TimingFailed {
		if production.NormalizeSourceFormat(episode.SourceFormat) != production.SourceNovel {
			return &dramaTextOutputIssue{message: "本集素材类型已修改，无法沿用已有分镜，请确认后重新改编本集"}
		}
		unchanged, err := r.s.repo.DramaChaptersUnchangedSince(episode.ProjectID, decodeStringList(episode.ChapterIDsJSON), task.CreatedAt)
		if err != nil {
			return &dramaSyncDeferred{err: err}
		}
		if !unchanged {
			return &dramaTextOutputIssue{message: "原文已修改，无法沿用已有分镜，请确认后重新改编本集"}
		}
	}
	episode.NovelDialogueMode = payload.NovelDialogueMode
	if episode.NovelDialogueMode == production.NovelDialogueAdapted {
		chapters, err := r.loadEpisodeSources(episode)
		if err != nil {
			return err
		}
		texts := make([]string, len(chapters))
		for index, chapter := range chapters {
			texts[index] = chapter.Text
		}
		if _, missing := production.CheckAdaptedDialogueSources(texts, scripted); len(missing) > 0 {
			return &dramaTextOutputIssue{message: "改编台词需要本集原文中连续、可定位的 sourceQuote（1 至 300 字）：" + strings.Join(missing[:min(3, len(missing))], "、")}
		}
	}
	if payload.Rewrite != nil {
		payload.Rewrite.runWhilePaused = job.RunWhilePaused
	}
	return r.applyScriptShots(episode, scripted, production.ParseScriptCast(text), production.ParseScriptEpisode(text), false, payload.Rewrite)
}

// applyDirectStoryboard 用户上传的分镜能直接解析时跳过文本模型，镜头与台词原样入库。返回是否已处理。
func (r *dramaRun) applyDirectStoryboard(e *model.DramaEpisode) (bool, error) {
	if production.NormalizeSourceFormat(e.SourceFormat) != production.SourceStoryboard {
		return false, nil
	}
	chapters, err := r.loadEpisodeSources(e)
	if err != nil || len(chapters) == 0 {
		return false, err
	}
	texts := make([]string, 0, len(chapters))
	for _, chapter := range chapters {
		texts = append(texts, chapter.Text)
	}
	parse := production.ParseStoryboardSource
	if e.Passthrough {
		parse = production.ParsePassthroughStoryboard
	}
	scripted, err := parse(strings.Join(texts, "\n"))
	if err == nil {
		if scripted == nil {
			return false, nil
		}
		e.NovelDialogueMode = ""
		err = r.applyScriptShots(e, scripted, nil, production.ScriptEpisode{}, true, nil)
	}
	if err != nil {
		_, saveErr := r.s.repo.UpdateDramaEpisodeIfRevision(e.ID, e.Revision, map[string]any{"error": "分镜导入失败：" + err.Error()})
		return true, saveErr
	}
	return true, nil
}

// applyScriptShots 把镜头表写入本集：解析角色、道具与场景引用，按分镜规则计时并切分剧情段。
// hints 是剧本给出的新设定外观，用于即时建档；info 补齐逐集追加时缺少的梗概。
// imported 表示镜头来自用户分镜：写明的时长照写执行，只有模型写的剧本才按镜头节奏夹紧。
func (r *dramaRun) applyScriptShots(episode *model.DramaEpisode, scripted []production.ScriptShot, hints []production.ScriptCast, info production.ScriptEpisode, imported bool, rewrite *dramaRewriteSteps) error {
	casts, err := r.s.repo.DramaCasts(r.project.ID)
	if err != nil {
		return err
	}
	// 本集对应的原著章节序号（从 1 起），用于按章节选默认造型。
	chapterNumbers, err := r.dramaEpisodeChapterNumbers(episode)
	if err != nil {
		return err
	}
	hintByKey := map[string]production.ScriptCast{}
	lookHints := map[string]production.ScriptCast{}
	for _, hint := range hints {
		if hint.Kind == "look" {
			lookHints[production.NormalizeName(hint.Name)+"|"+production.NormalizeName(hint.Look)] = hint
			continue
		}
		hintByKey[hint.Kind+"|"+production.NormalizeName(hint.Name)] = hint
	}
	characters, props, scenes := dramaKindIndex(casts, "character"), dramaKindIndex(casts, "prop"), dramaKindIndex(casts, "scene")
	now := time.Now()
	var created []model.DramaCast
	position := len(casts)
	// looksByCharacter 既含作品圣经建的造型，也含本集剧本即时建的造型；按名称找本镜要用的造型行。
	looksByCharacter := map[string][]model.DramaCast{}
	for _, cast := range casts {
		if cast.Kind == "character" && cast.ParentID != "" {
			looksByCharacter[cast.ParentID] = append(looksByCharacter[cast.ParentID], cast)
		}
	}
	resolve := func(index *production.CastIndex, kind string, name string) string {
		name = strings.TrimSpace(name)
		if name == "" || production.IsNarrator(name) {
			return ""
		}
		if id, ok := index.Lookup(name); ok {
			return id
		}
		// 剧本里首次出现的人物或地点即时建档，后续集通过别名归并复用；剧本给了外观就一并写入，参考图才有依据。
		cast := model.DramaCast{ID: newID(), ProjectID: r.project.ID, Kind: kind, Name: truncateRunes(name, 60), AliasesJSON: "[]", Position: position, CreatedAt: now, UpdatedAt: now}
		if hint, ok := hintByKey[kind+"|"+production.NormalizeName(name)]; ok {
			cast.Appearance = truncateRunes(hint.Appearance, 1000)
			if kind == "character" {
				cast.VoiceInstructions = truncateRunes(hint.Voice, 500)
			}
		}
		position++
		created = append(created, cast)
		index.Add(cast.ID, cast.Name)
		return cast.ID
	}
	// resolveLook 为出镜角色挑出本镜造型行 ID：先看镜头指定的造型名，再看本集默认造型；
	// 剧本给了新造型名（looks 里有、设定表没有）时即时建一行造型。chapters 是本集章节序号。
	resolveLook := func(characterID, chosen string) string {
		if characterID == "" {
			return ""
		}
		existing := looksByCharacter[characterID]
		if id := dramaResolveShotLook(model.DramaCast{ID: characterID}, existing, chosen, chapterNumbers); id != "" {
			return id
		}
		name := strings.TrimSpace(chosen)
		if name == "" || production.IsBaseLookName(name) || len(existing) >= production.MaxCharacterLooks {
			return ""
		}
		hint, ok := lookHints[dramaLookHintKey(casts, characterID)+"|"+production.NormalizeName(name)]
		if !ok || strings.TrimSpace(hint.Appearance) == "" {
			return ""
		}
		appearanceKey := production.NormalizeName(hint.Appearance)
		for _, cast := range append(append([]model.DramaCast{}, casts...), created...) {
			if cast.ID == characterID && production.NormalizeName(cast.Appearance) == appearanceKey {
				return ""
			}
			if cast.ParentID == characterID && production.NormalizeName(cast.Appearance) == appearanceKey {
				return cast.ID
			}
		}
		look := model.DramaCast{ID: newID(), ProjectID: r.project.ID, Kind: "character", ParentID: characterID, Name: dramaCastName(casts, created, characterID), LookName: truncateRunes(name, 60), Appearance: truncateRunes(hint.Appearance, 1000), Position: position, CreatedAt: now, UpdatedAt: now}
		position++
		created = append(created, look)
		looksByCharacter[characterID] = append(looksByCharacter[characterID], look)
		return look.ID
	}
	shots := make([]model.DramaShot, 0, len(scripted))
	for index, item := range scripted {
		// 剧本列出的人物与道具全部挂到镜头上；每段实际发几张参考图由“每段最多参考图”和模型上限决定，人物优先。
		castIDs := []string{}
		lookIDs := []string{}
		resolveCharacter := func(name string) {
			id := resolve(characters, "character", name)
			if id == "" || containsString(castIDs, id) {
				return
			}
			castIDs = append(castIDs, id)
			if lookID := resolveLook(id, item.Looks[strings.TrimSpace(name)]); lookID != "" && !containsString(lookIDs, lookID) {
				lookIDs = append(lookIDs, lookID)
			}
		}
		for _, name := range item.Characters {
			resolveCharacter(name)
		}
		resolveCharacter(item.Speaker)
		propIDs := []string{}
		for _, name := range item.Props {
			if id := resolve(props, "prop", name); id != "" && !containsString(propIDs, id) {
				propIDs = append(propIDs, id)
			}
		}
		scripted[index].SceneCastID = resolve(scenes, "scene", item.Scene)
		shot := model.DramaShot{ID: newID(), ProjectID: r.project.ID, EpisodeID: episode.ID, Position: index, Scene: truncateRunes(item.Scene, 120), SceneCastID: scripted[index].SceneCastID, CastIDsJSON: encodeStringList(castIDs), LookCastIDsJSON: encodeStringList(lookIDs), PropIDsJSON: encodeStringList(propIDs), Speaker: truncateRunes(item.Speaker, 60), Dialogue: truncateRunes(item.Dialogue, dramaMaxDialogueRunes), Action: truncateRunes(item.Action, 1000), ShotSize: truncateRunes(item.ShotSize, 30), Camera: truncateRunes(item.Camera, 60), ImagePrompt: truncateRunes(item.ImagePrompt, 2000), VideoPrompt: truncateRunes(item.VideoPrompt, 2000), SourceQuote: truncateRunes(item.SourceQuote, 300), Transition: production.NormalizeTransition(item.Transition), CreatedAt: now, UpdatedAt: now}
		if imported && episode.Passthrough {
			shot.SourceNumber, shot.Dialogue, shot.Action = item.SourceNumber, item.Dialogue, item.Action
			shot.ImagePrompt, shot.VideoPrompt = item.ImagePrompt, item.VideoPrompt
			shot.Scene, shot.Speaker, shot.ShotSize, shot.Camera, shot.SourceQuote = item.Scene, item.Speaker, item.ShotSize, item.Camera, item.SourceQuote
		}
		shots = append(shots, shot)
	}
	var durations []int64
	var segments []production.Segment
	locked := imported && episode.Passthrough
	if locked {
		durations, segments = production.PassthroughTiming(scripted)
	} else {
		profile, err := r.s.dramaVideoProfile(r.settings.Models.Video)
		if err != nil {
			return err
		}
		var timingErr error
		durations, segments, timingErr = dramaScriptTiming(r.settings, scripted, episode.SourceFormat, imported, profile)
		if timingErr != nil {
			var modelTiming *production.EpisodeModelTimingError
			return &dramaTextOutputIssue{message: timingErr.Error(), timingConflict: errors.As(timingErr, &modelTiming)}
		}
	}
	var total int64
	for index, segment := range segments {
		for position := segment.Start; position < segment.End; position++ {
			shots[position].SegmentIndex = index
			if locked {
				shots[position].SegmentTitle = segment.Title
			} else {
				shots[position].SegmentTitle = truncateRunes(segment.Title, 120)
			}
			shots[position].DurationMs = durations[position]
			total += durations[position]
		}
	}
	fields := map[string]any{"shot_count": len(shots), "duration_ms": total, "stage": model.DramaEpisodePrompts, "error": "", "approved": false, "novel_dialogue_mode": episode.NovelDialogueMode}
	if strings.TrimSpace(episode.Synopsis) == "" && info.Synopsis != "" {
		fields["synopsis"], fields["hook"], fields["cliffhanger"] = truncateRunes(info.Synopsis, 1000), truncateRunes(info.Hook, 300), truncateRunes(info.Cliffhanger, 300)
	}
	revision := episode.Revision
	if rewrite != nil {
		fields["final_stale"] = episode.FinalResourceID != ""
		for index := range created {
			if r.assetsReleased() {
				created[index].ImageStatus = model.DramaMediaQueued
			} else {
				created[index].ImageStatus = model.DramaMediaDraft
			}
		}
	}
	var applied bool
	extract := lateAssetExtractJob(episode, created)
	err = r.s.repo.Transaction(func(repo *repository.Repository) error {
		var saveErr error
		applied, saveErr = repo.ApplyDramaScript(episode.ID, &revision, fields, shots)
		if saveErr != nil || !applied {
			return saveErr
		}
		if err := repo.CreateDramaCasts(created); err != nil {
			return err
		}
		if locked {
			rows, err := repo.DramaSegments(episode.ID)
			if err != nil {
				return err
			}
			for _, row := range rows {
				group := segments[row.SegmentIndex]
				var parts []string
				var span int64
				for _, shot := range shots[group.Start:group.End] {
					body := shot.VideoPrompt
					if body == "" {
						body = strings.Join(nonEmpty(shot.Scene, shot.ShotSize, shot.Camera, shot.ImagePrompt, shot.Action), "\n")
					}
					if shot.Dialogue != "" && !strings.Contains(body, shot.Dialogue) {
						body = strings.Join(nonEmpty(body, strings.Join(nonEmpty(shot.Speaker, shot.Dialogue), "：")), "\n")
					}
					parts = append(parts, body)
					span += shot.DurationMs
				}
				if err := repo.UpdateDramaSegmentFields(row.ID, map[string]any{"video_prompt_override": strings.Join(parts, "\n"), "prompt_status": model.DramaMediaReady, "prompt_content_duration_ms": span}); err != nil {
					return err
				}
			}
		}
		if extract != nil {
			if err := repo.CreateDramaJobs([]model.DramaJob{*extract}); err != nil {
				return err
			}
		}
		if rewrite == nil {
			return nil
		}
		segments, err := repo.DramaSegments(episode.ID)
		if err != nil {
			return err
		}
		return queueEpisodeRewritePrompts(repo, episode, segments, rewrite)
	})
	if err == nil && applied && extract != nil {
		if r.active == nil {
			r.active = map[string]bool{}
		}
		r.active[dramaJobKey(extract.Kind, episode.ID, "", extract.CastID)] = true
	}
	return err
}

// dramaMaxDialogueRunes 是单镜台词的存储上限；远高于分镜规则的单镜字数，只防异常输入，不用于裁剪正常台词。
const dramaMaxDialogueRunes = 500

// dramaEpisodeChapterNumbers 返回本集引用的原著章节序号（从 1 起，即 position+1），按序号升序去重。
func (r *dramaRun) dramaEpisodeChapterNumbers(episode *model.DramaEpisode) ([]int, error) {
	ids := decodeStringList(episode.ChapterIDsJSON)
	if len(ids) == 0 {
		return nil, nil
	}
	units, err := r.s.repo.DramaChaptersByIDs(r.project.ID, ids)
	if err != nil {
		return nil, err
	}
	numbers := make([]int, 0, len(units))
	for _, unit := range units {
		numbers = append(numbers, unit.Position+1)
	}
	return numbers, nil
}

// dramaLookHintKey 返回角色的标准名归一后作为造型提示键的前缀；造型提示按角色名 + 造型名归并。
func dramaLookHintKey(casts []model.DramaCast, characterID string) string {
	for _, cast := range casts {
		if cast.ID == characterID {
			return production.NormalizeName(cast.Name)
		}
	}
	return ""
}

// dramaCastName 在已入库与本轮新建的设定里找角色名，供造型行沿用。
func dramaCastName(casts, created []model.DramaCast, characterID string) string {
	for _, cast := range append(append([]model.DramaCast{}, casts...), created...) {
		if cast.ID == characterID {
			return cast.Name
		}
	}
	return ""
}

func dramaKindIndex(casts []model.DramaCast, kind string) *production.CastIndex {
	index := production.NewCastIndex()
	for _, cast := range casts {
		if cast.Kind == kind {
			index.Add(cast.ID, append([]string{cast.Name}, decodeStringList(cast.AliasesJSON)...)...)
		}
	}
	return index
}

// dramaTaskResource 从任务结果中取第一个媒体资源 ID；兼容 storageKey 与裸 resourceId 两种写法。
func dramaTaskResource(task *model.Task) string {
	if id, _ := taskOutputResource(task.ResultJSON, task.Type); id != "" {
		return id
	}
	var value any
	if json.Unmarshal([]byte(task.ResultJSON), &value) != nil {
		return ""
	}
	var find func(any) string
	find = func(node any) string {
		switch item := node.(type) {
		case map[string]any:
			if id, ok := item["resourceId"].(string); ok && strings.TrimSpace(id) != "" {
				return strings.TrimSpace(id)
			}
			for _, child := range item {
				if id := find(child); id != "" {
					return id
				}
			}
		case []any:
			for _, child := range item {
				if id := find(child); id != "" {
					return id
				}
			}
		}
		return ""
	}
	return find(value)
}

func (r *dramaRun) applyCastImage(job *model.DramaJob, task *model.Task) error {
	resourceID := dramaTaskResource(task)
	if resourceID == "" {
		return errors.New("参考图任务没有返回图片")
	}
	// 版本始终入库；只有槽位仍在等待本任务时才切换当前参考图，用户期间发起的重做不会被旧结果覆盖。
	if err := r.s.repo.CreateDramaTake(&model.DramaTake{ID: newID(), ProjectID: r.project.ID, OwnerID: job.CastID, Kind: "cast", ResourceID: resourceID, TaskID: task.ID, Prompt: truncateRunes(task.Prompt, 2000), CreatedAt: time.Now()}); err != nil {
		return err
	}
	// 有的模型会无视尺寸参数出方图：画幅明显不符时不设为当前参考图（否则会带进每个剧情段），
	// 结果保留在版本记录里，设定标记失败并写明实际尺寸。
	if cast, err := r.s.repo.DramaCast(r.project.ID, job.CastID); err == nil {
		ratio := r.castImageRatio(cast.Kind)
		if resource, err := r.s.repo.ResourceForUser(r.project.UserID, resourceID); err == nil && resource != nil && dramaImageRatioMismatch(resource.Width, resource.Height, ratio) {
			return &dramaResultIssue{message: fmt.Sprintf("图片模型返回了 %d×%d（%s）的参考图，与要求的 %s 不符；结果已保留在版本记录中，请换用支持 %s 的图片模型后重新生成", resource.Width, resource.Height, dramaRatioLabel(fmt.Sprintf("%dx%d", resource.Width, resource.Height)), ratio, ratio)}
		}
	}
	_, err := r.s.repo.UpdateDramaCastIf(job.CastID, []string{model.DramaMediaRunning, model.DramaMediaQueued}, map[string]any{"image_resource_id": resourceID, "image_status": model.DramaMediaReady, "image_version": gorm.Expr("image_version + 1")})
	return err
}

func (r *dramaRun) applyRender(job *model.DramaJob, task *model.Task) error {
	var result timelineRenderResult
	if err := json.Unmarshal([]byte(task.ResultJSON), &result); err != nil || result.ResourceID == "" {
		return errors.New("成片渲染没有返回视频")
	}
	episode, err := r.s.repo.DramaEpisode(r.project.ID, job.EpisodeID)
	if err != nil {
		return err
	}
	if err := r.s.repo.CreateDramaTake(&model.DramaTake{ID: newID(), ProjectID: r.project.ID, OwnerID: episode.ID, Kind: "final", ResourceID: result.ResourceID, TaskID: task.ID, DurationMs: result.DurationMs, CreatedAt: time.Now()}); err != nil {
		return err
	}
	var payload dramaRenderRevision
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return err
	}
	if episode.Revision != payload.Revision || (job.Kind == model.DramaJobRender && episode.Stage != model.DramaEpisodeRender) {
		return nil
	}
	fields := map[string]any{"final_resource_id": result.ResourceID, "subtitle_srt": result.SubtitleSRT, "final_stale": payload.Incomplete}
	if !payload.Incomplete && (episode.Stage == model.DramaEpisodeRender || episode.Stage == model.DramaEpisodeDone || (episode.Stage == model.DramaEpisodeVideo && !r.needsReview(episode) && !r.mediaHeld(episode) && !r.sampleBlocked(episode))) {
		fields["duration_ms"], fields["stage"], fields["error"] = result.DurationMs, model.DramaEpisodeDone, ""
	}
	_, err = r.s.repo.UpdateDramaEpisodeIfRevision(episode.ID, episode.Revision, fields)
	return err
}

// ===== 任务构建 =====
