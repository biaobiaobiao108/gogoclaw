package evolution

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
)

func (rt *Runtime) RunColdPathOnce(ctx context.Context, workspace string) error {
	if rt == nil || !rt.cfg.Enabled || workspace == "" {
		return nil
	}

	mode := rt.cfg.EffectiveMode()
	runID := fmt.Sprintf("%d", rt.now().UnixNano())
	if mode == "" || mode == "observe" {
		logger.DebugCF("evolution", "Skipped cold path run", map[string]any{
			"workspace": workspace,
			"mode":      mode,
			"run_id":    runID,
		})
		return nil
	}

	logger.InfoCF("evolution", "Started cold path run", map[string]any{
		"workspace": workspace,
		"mode":      mode,
		"run_id":    runID,
	})

	unlock, err := rt.lockWorkspace(workspace)
	if err != nil {
		return err
	}
	defer unlock()

	if rt.recordModelUsage != nil {
		ctx = context.WithValue(ctx, modelUsageKey{}, rt.recordModelUsage)
	}
	store := rt.storeForWorkspace(workspace)
	if err := rt.importWorkspace(store); err != nil {
		return err
	}
	evidenceLimit := max(maxColdPathEvidence, rt.cfg.EffectiveMinTaskCount())
	taskRecords, err := store.loadPendingTasks(ctx, evidenceLimit)
	if err != nil {
		return err
	}
	patternRecords, err := store.LoadPatternRecords()
	if err != nil {
		return err
	}
	logger.DebugCF("evolution", "Loaded evolution records", map[string]any{
		"workspace":     workspace,
		"task_count":    len(taskRecords),
		"pattern_count": len(patternRecords),
		"run_id":        runID,
	})

	admittedCount := 0
	newRuleCount := 0
	if rt.patternClusterer != nil {
		var plans []llmCluster
		clusterer, planned := rt.patternClusterer.(*LLMPatternClusterer)
		inputs := taskRecords
		if planned {
			related, err := store.loadRelatedTasks(ctx, taskRecords, evidenceLimit)
			if err != nil {
				return err
			}
			plans, inputs = clusterer.planPatterns(ctx, workspace, taskRecords, related, patternRecords, rt.cfg.EffectiveMinSuccessRatio())
		}
		recordsForOrganizer, evidenceRecordsForOrganizer, inputErr := rt.recordsForColdPathInputs(
			ctx,
			workspace,
			inputs,
		)
		if inputErr != nil {
			return inputErr
		}
		decisions := evidenceRecordsForOrganizer
		if planned && len(taskRecords) == evidenceLimit {
			// Rotate a full window so ungrouped rows cannot hide newer evidence.
			now := rt.now().UTC()
			for i := range taskRecords {
				taskRecords[i].ConsideredAt = &now
			}
			decisions = mergeLearningRecordsByID(taskRecords, decisions)
		}
		if !planned {
			recordsForOrganizer = rt.filterRecordsByMinSuccessRatio(workspace, evidenceRecordsForOrganizer, recordsForOrganizer)
		}
		if err := store.SaveTaskDecisions(decisions); err != nil {
			return err
		}
		admittedCount = countTaskLearningRecords(recordsForOrganizer)
		logger.DebugCF("evolution", "Admitted task records for cold path", map[string]any{
			"workspace":       workspace,
			"admitted_tasks":  admittedCount,
			"organizer_input": len(recordsForOrganizer),
			"task_ids":        joinRecordIDs(recordsForOrganizer),
			"run_id":          runID,
		})
		var rules []LearningRecord
		var clusteredTaskIDs []string
		if planned {
			rules, clusteredTaskIDs = clusterer.validateAndBuildPatternsWithEvidence(
				workspace, plans, recordsForOrganizer, evidenceRecordsForOrganizer, patternRecords, rt.cfg.EffectiveMinSuccessRatio(),
			)
		} else if len(evidenceRecordsForOrganizer) == 0 || (len(patternRecords) == 0 && admittedCount < rt.cfg.EffectiveMinTaskCount()) {
			// Keep gathering evidence until there are enough successful samples.
		} else if clusterer, ok := rt.patternClusterer.(evidencePatternClusterer); ok {
			rules, clusteredTaskIDs, err = clusterer.BuildPatternsWithEvidence(
				ctx,
				workspace,
				recordsForOrganizer,
				evidenceRecordsForOrganizer,
				patternRecords,
				rt.cfg.EffectiveMinSuccessRatio(),
			)
		} else if admittedCount > 0 {
			rules, clusteredTaskIDs, err = rt.patternClusterer.BuildPatterns(
				ctx,
				workspace,
				recordsForOrganizer,
				patternRecords,
			)
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		newRuleCount = countNewPatterns(patternRecords, rules, workspace)
		logger.DebugCF("evolution", "Built learning patterns", map[string]any{
			"workspace":      workspace,
			"pattern_count":  len(rules),
			"new_patterns":   newRuleCount,
			"admitted_tasks": admittedCount,
			"patterns":       summarizePatternRecords(rules),
			"run_id":         runID,
		})
		if len(rules) > 0 {
			merged := mergePatternRecords(patternRecords, rules, workspace)
			if mergeErr := store.MergePatternRecords(rules); mergeErr != nil {
				return mergeErr
			}
			patternRecords = merged
		}
		if len(clusteredTaskIDs) > 0 {
			if markErr := markTaskRecordsClustered(store, clusteredTaskIDs); markErr != nil {
				return markErr
			}
		}
	}

	generator := rt.draftGeneratorForWorkspace(workspace)
	if generator == nil {
		logger.DebugCF("evolution", "Skipped drafting because no draft generator is available", map[string]any{
			"workspace": workspace,
			"run_id":    runID,
		})
		return nil
	}

	recaller := rt.skillsRecallerForWorkspace(workspace)
	readyRules := filterReadyRules(patternRecords, workspace)
	if len(readyRules) == 0 {
		logger.DebugCF("evolution", "Finished cold path run without ready patterns", map[string]any{
			"workspace":      workspace,
			"record_count":   len(taskRecords),
			"new_patterns":   newRuleCount,
			"admitted_tasks": admittedCount,
			"run_id":         runID,
		})
		return nil
	}

	existingDrafts, err := store.LoadDrafts()
	if err != nil {
		return err
	}
	processedRules := 0
	const maxDraftsPerRun = 8
	for _, rule := range readyRules {
		if processedRules == maxDraftsPerRun {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		version := evidenceVersion(rule)
		if hasDraftForEvidence(existingDrafts, workspace, rule.ID, version, rule.UpdatedAt) {
			continue
		}
		evidenceTasks, err := store.loadTaskEvidence(ctx, recentEvidenceIDs(patternEvidenceIDs(rule)))
		if err != nil {
			return err
		}
		evidence := draftEvidenceForRule(rule, evidenceTasks)
		rule = enrichRuleWithDraftEvidence(rule, evidence)
		if shouldWaitForMoreDraftEvidence(existingDrafts, rule) {
			continue
		}
		matches, err := recaller.RecallSimilarSkills(rule)
		if err != nil {
			return err
		}
		logger.DebugCF("evolution", "Generating skill draft", map[string]any{
			"workspace":           workspace,
			"pattern_id":          rule.ID,
			"matched_skill_count": len(matches),
			"pattern_info":        summarizePatternRecord(rule),
			"run_id":              runID,
		})

		draft, err := generateDraftWithEvidence(ctx, generator, rule, matches, evidence)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		draft.ID = "draft-" + rule.ID + "-" + version[:12]
		draft.EvidenceVersion = version
		draft.EvidenceIDs = append([]string(nil), recentEvidenceIDs(patternEvidenceIDs(rule))...)
		draft.EvidenceCount = len(patternEvidenceIDs(rule))
		draft.EvidenceSuccesses = len(rule.TaskRecordIDs)
		draft.EvidenceRoute = draftEvidenceRoute(rule)
		draft = rt.finalizeDraft(workspace, rule, matches, evidence, draft)
		if draft.Status == DraftStatusCandidate {
			current, exists, loadErr := loadCurrentSkillBody(workspace, draft.TargetSkillName)
			if loadErr == nil {
				_, loadErr = checkedRenderedDraft(draft, current, exists)
			}
			if loadErr != nil {
				draft.Status = DraftStatusQuarantined
				draft.ScanFindings = append(draft.ScanFindings, loadErr.Error())
			} else {
				draft.BaseVersion = skillVersion(current, exists)
			}
		}
		changes := []SkillDraft{draft}
		if draft.Status == DraftStatusCandidate {
			for _, previous := range existingDrafts {
				if previous.WorkspaceID == workspace && previous.SourceRecordID == rule.ID &&
					previous.Status == DraftStatusCandidate && previous.ID != draft.ID {
					if previous.PublishedVersion != "" {
						base, err := currentSkillVersion(workspace, previous.TargetSkillName)
						if err != nil {
							return err
						}
						if base != previous.BaseVersion {
							continue // The publication may already be live.
						}
						previous.PublishedVersion = ""
						previous.BackupPath = ""
					}
					previous.Status = DraftStatusSuperseded
					changes = append(changes, previous)
				}
			}
		}
		if err := store.SaveDrafts(changes); err != nil {
			return err
		}
		processedRules++
	}

	logger.InfoCF("evolution", "Finished cold path run", map[string]any{
		"workspace":          workspace,
		"ready_patterns":     len(readyRules),
		"processed_patterns": processedRules,
		"new_patterns":       newRuleCount,
		"run_id":             runID,
	})
	return nil
}

const maxColdPathEvidence = 48

func (rt *Runtime) recordsForColdPathInputs(
	ctx context.Context,
	workspace string,
	records []LearningRecord,
) ([]LearningRecord, []LearningRecord, error) {
	var candidates []LearningRecord
	for _, record := range records {
		if record.WorkspaceID == workspace && coldPathEvidenceRejectReason(record) == "" {
			candidates = append(candidates, record)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if (a.ConsideredAt == nil) != (b.ConsideredAt == nil) {
			return a.ConsideredAt == nil
		}
		if a.ConsideredAt != nil && !a.ConsideredAt.Equal(*b.ConsideredAt) {
			return a.ConsideredAt.Before(*b.ConsideredAt)
		}
		return a.CreatedAt.Before(b.CreatedAt)
	})
	judge := rt.successJudgeForWorkspace(workspace)
	judgeKey := ""
	if keyed, ok := judge.(interface{ cacheKey() string }); ok {
		judgeKey = keyed.cacheKey()
	}
	now := rt.now().UTC()
	var pending []int
	for i := range candidates {
		record := &candidates[i]
		record.ConsideredAt = &now
		if record.TurnStatus != "" {
			completed := record.TurnStatus == "completed"
			record.Success = &completed
		}
		if record.Success == nil || !*record.Success || judge == nil {
			continue
		}
		if judgeKey != "" && record.JudgedBy == judgeKey && record.JudgedSuccess != nil {
			record.Success = record.JudgedSuccess
			continue
		}
		pending = append(pending, i)
	}
	if err := judgePendingTasks(ctx, judge, judgeKey, candidates, pending); err != nil {
		return nil, nil, err
	}
	var admitted []LearningRecord
	for _, record := range candidates {
		if record.Success != nil && *record.Success {
			admitted = append(admitted, record)
		}
	}
	return admitted, candidates, nil
}

func judgePendingTasks(ctx context.Context, judge SuccessJudge, judgeKey string, records []LearningRecord, pending []int) error {
	batch, batched := judge.(batchSuccessJudge)
	batchSize := 1
	if batched {
		batchSize = successJudgeBatchSize
	}
	for len(pending) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		indices := pending[:min(batchSize, len(pending))]
		var decisions []TaskSuccessDecision
		var err error
		if batched {
			selected := make([]LearningRecord, len(indices))
			for i, index := range indices {
				selected[i] = records[index]
			}
			decisions, err = batch.judgeTaskRecords(ctx, selected)
		} else {
			var decision TaskSuccessDecision
			decision, err = judge.JudgeTaskRecord(ctx, records[indices[0]])
			decisions = []TaskSuccessDecision{decision}
		}
		if err != nil {
			return err
		}
		known := 0
		for i, index := range indices {
			record := &records[index]
			if decisions[i].Deferred {
				record.Success, record.JudgedSuccess, record.JudgedBy = nil, nil, ""
				continue
			}
			record.Success = &decisions[i].Success
			record.JudgedSuccess, record.JudgedBy = record.Success, judgeKey
			known++
		}
		pending = pending[len(indices):]
		if known == 0 {
			for _, index := range pending {
				records[index].Success = nil
			}
			break
		}
	}
	return ctx.Err()
}

func learningToolOutcomes(executions []ToolExecutionRecord) []ToolExecutionRecord {
	var outcomes []ToolExecutionRecord
	for _, execution := range executions[:min(len(executions), 16)] {
		outcomes = append(outcomes, ToolExecutionRecord{Name: execution.Name, Success: execution.Success})
	}
	return outcomes
}

func (rt *Runtime) filterRecordsByMinSuccessRatio(
	workspace string,
	allRecords []LearningRecord,
	admittedRecords []LearningRecord,
) []LearningRecord {
	minRatio := rt.cfg.EffectiveMinSuccessRatio()
	if minRatio <= 0 {
		return admittedRecords
	}

	type successStats struct {
		success int
		total   int
	}
	statsByKey := make(map[string]successStats)
	for _, record := range allRecords {
		key, ok := coldPathSuccessRatioKey(workspace, record)
		if !ok {
			continue
		}
		stats := statsByKey[key]
		stats.total++
		if record.Success != nil && *record.Success {
			stats.success++
		}
		statsByKey[key] = stats
	}

	out := make([]LearningRecord, 0, len(admittedRecords))
	for _, record := range admittedRecords {
		if !isTaskRecordKind(record.Kind) {
			out = append(out, record)
			continue
		}
		key, ok := coldPathSuccessRatioKey(workspace, record)
		if !ok {
			continue
		}
		stats := statsByKey[key]
		if stats.total == 0 {
			continue
		}
		ratio := float64(stats.success) / float64(stats.total)
		if ratio < minRatio {
			logger.DebugCF("evolution", "Rejected task record below cold path success ratio", map[string]any{
				"workspace":         workspace,
				"record_id":         record.ID,
				"success_ratio":     ratio,
				"min_success_ratio": minRatio,
				"success_count":     stats.success,
				"total_count":       stats.total,
			})
			continue
		}
		out = append(out, record)
	}
	return out
}

func coldPathSuccessRatioKey(workspace string, record LearningRecord) (string, bool) {
	if !isTaskRecordKind(record.Kind) || record.WorkspaceID != workspace {
		return "", false
	}
	if record.Status != "" && record.Status != RecordStatus("new") {
		return "", false
	}
	if strings.EqualFold(strings.TrimSpace(record.SessionKey), "heartbeat") {
		return "", false
	}
	if strings.EqualFold(strings.TrimSpace(record.FinalOutput), "HEARTBEAT_OK") {
		return "", false
	}
	if strings.TrimSpace(record.Summary) == "" {
		return "", false
	}
	key := heuristicClusterKey(record)
	if key == "" {
		return "", false
	}
	return key, true
}

func coldPathEvidenceRejectReason(record LearningRecord) string {
	if !isTaskRecordKind(record.Kind) {
		return "not a task record"
	}
	if record.Success == nil {
		return "task success unknown"
	}
	if record.Status != "" && record.Status != RecordStatus("new") {
		return "task already processed"
	}
	if strings.EqualFold(strings.TrimSpace(record.SessionKey), "heartbeat") {
		return "heartbeat session"
	}
	if strings.EqualFold(strings.TrimSpace(record.FinalOutput), "HEARTBEAT_OK") {
		return "heartbeat output"
	}
	if strings.TrimSpace(record.Summary) == "" {
		return "missing summary"
	}
	if *record.Success && strings.TrimSpace(record.FinalOutput) == "" && len(record.ToolExecutions) == 0 {
		return "missing completion evidence"
	}
	return ""
}

func (rt *Runtime) storeForWorkspace(workspace string) *Store {
	paths := NewPaths(workspace, rt.cfg.StateDir)
	if rt.store != nil && rt.store.paths.RootDir == paths.RootDir && rt.store.paths.Workspace == paths.Workspace {
		return rt.store
	}
	return NewStore(paths)
}

func (rt *Runtime) skillsRecallerForWorkspace(workspace string) *SkillsRecaller {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.skillsRecaller == nil || rt.skillsRecaller.workspace != workspace {
		rt.skillsRecaller = NewSkillsRecaller(workspace)
	}
	return rt.skillsRecaller
}

func (rt *Runtime) draftGeneratorForWorkspace(workspace string) DraftGenerator {
	if rt.generatorFactory != nil {
		if generator := rt.generatorFactory(workspace); generator != nil {
			return generator
		}
	}
	if rt.draftGenerator != nil {
		return rt.draftGenerator
	}
	return NewDefaultDraftGenerator(workspace)
}

func (rt *Runtime) successJudgeForWorkspace(workspace string) SuccessJudge {
	if rt.successJudgeFactory != nil {
		if judge := rt.successJudgeFactory(workspace); judge != nil {
			return judge
		}
	}
	if rt.successJudge != nil {
		return rt.successJudge
	}
	return &HeuristicSuccessJudge{}
}
