package evolution

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

type LLMPatternClusterer struct {
	provider providers.LLMProvider
	model    string
	fallback PatternClusterer
	minCount int
	now      func() time.Time
	plans    sync.Map
}

type llmClusterResponse struct {
	Clusters []llmCluster `json:"clusters"`
}

type llmCluster struct {
	Label         string   `json:"label"`
	Summary       string   `json:"summary"`
	TaskRecordIDs []string `json:"task_record_ids"`
	Reason        string   `json:"cluster_reason"`
}

func NewLLMPatternClusterer(
	provider providers.LLMProvider,
	model string,
	fallback PatternClusterer,
	minCount int,
	now func() time.Time,
) *LLMPatternClusterer {
	if fallback == nil {
		fallback = NewHeuristicPatternClusterer(minCount, now)
	}
	if minCount <= 0 {
		minCount = 3
	}
	if now == nil {
		now = time.Now
	}
	return &LLMPatternClusterer{
		provider: provider,
		model:    strings.TrimSpace(model),
		fallback: fallback,
		minCount: minCount,
		now:      now,
	}
}

func (c *LLMPatternClusterer) BuildPatterns(
	ctx context.Context,
	workspace string,
	tasks []LearningRecord,
	existing []LearningRecord,
) ([]LearningRecord, []string, error) {
	if c == nil {
		return NewHeuristicPatternClusterer(0, nil).BuildPatterns(ctx, workspace, tasks, existing)
	}
	fallback := c.fallback
	if fallback == nil {
		fallback = NewHeuristicPatternClusterer(c.minCount, c.now)
	}
	if c.provider == nil {
		return fallback.BuildPatterns(ctx, workspace, tasks, existing)
	}
	model := strings.TrimSpace(c.model)
	if model == "" {
		model = strings.TrimSpace(c.provider.GetDefaultModel())
	}
	if model == "" {
		return fallback.BuildPatterns(ctx, workspace, tasks, existing)
	}

	callCtx, cancel := withLLMCallTimeout(ctx, llmPatternClusterTimeout)
	defer cancel()
	resp, err := c.provider.Chat(callCtx, []providers.Message{
		{
			Role:    "system",
			Content: "Cluster agent task records by task meaning. Return exactly one JSON object with clusters:[{label,summary,task_record_ids,cluster_reason}]. No markdown fences.",
		},
		{
			Role:    "user",
			Content: buildPatternClusterPrompt(workspace, tasks, existing),
		},
	}, nil, model, map[string]any{"temperature": 0})
	if err != nil || resp == nil || strings.TrimSpace(resp.Content) == "" {
		return fallback.BuildPatterns(ctx, workspace, tasks, existing)
	}

	payload, ok := parseLLMClusterResponse(resp.Content)
	if !ok {
		return fallback.BuildPatterns(ctx, workspace, tasks, existing)
	}
	patterns, clusteredIDs := c.validateAndBuildPatterns(workspace, payload.Clusters, tasks, existing)
	if len(patterns) == 0 {
		return fallback.BuildPatterns(ctx, workspace, tasks, existing)
	}
	return patterns, clusteredIDs, nil
}

func (c *LLMPatternClusterer) BuildPatternsWithEvidence(
	ctx context.Context,
	workspace string,
	successfulTasks []LearningRecord,
	evidenceTasks []LearningRecord,
	existing []LearningRecord,
	minSuccessRatio float64,
) ([]LearningRecord, []string, error) {
	if c == nil {
		return NewHeuristicPatternClusterer(0, nil).BuildPatterns(ctx, workspace, successfulTasks, existing)
	}
	fallback := c.fallback
	if fallback == nil {
		fallback = NewHeuristicPatternClusterer(c.minCount, c.now)
	}
	if c.provider == nil {
		return buildFallbackPatternsWithEvidence(
			ctx,
			fallback,
			workspace,
			successfulTasks,
			evidenceTasks,
			existing,
			minSuccessRatio,
		)
	}
	model := strings.TrimSpace(c.model)
	if model == "" {
		model = strings.TrimSpace(c.provider.GetDefaultModel())
	}
	if model == "" {
		return buildFallbackPatternsWithEvidence(
			ctx,
			fallback,
			workspace,
			successfulTasks,
			evidenceTasks,
			existing,
			minSuccessRatio,
		)
	}
	if len(evidenceTasks) == 0 {
		evidenceTasks = successfulTasks
	}

	callCtx, cancel := withLLMCallTimeout(ctx, llmPatternClusterTimeout)
	defer cancel()
	resp, err := c.provider.Chat(callCtx, []providers.Message{
		{
			Role:    "system",
			Content: "Cluster agent task records by task meaning. Include successful and failed task IDs in the same cluster when they share the same reusable meaning. Return exactly one JSON object with clusters:[{label,summary,task_record_ids,cluster_reason}]. No markdown fences.",
		},
		{
			Role:    "user",
			Content: buildPatternClusterPrompt(workspace, evidenceTasks, existing),
		},
	}, nil, model, map[string]any{"temperature": 0})
	if err != nil || resp == nil || strings.TrimSpace(resp.Content) == "" {
		return buildFallbackPatternsWithEvidence(
			ctx,
			fallback,
			workspace,
			successfulTasks,
			evidenceTasks,
			existing,
			minSuccessRatio,
		)
	}

	payload, ok := parseLLMClusterResponse(resp.Content)
	if !ok {
		return buildFallbackPatternsWithEvidence(
			ctx,
			fallback,
			workspace,
			successfulTasks,
			evidenceTasks,
			existing,
			minSuccessRatio,
		)
	}
	if len(payload.Clusters) == 0 {
		return buildFallbackPatternsWithEvidence(
			ctx,
			fallback,
			workspace,
			successfulTasks,
			evidenceTasks,
			existing,
			minSuccessRatio,
		)
	}
	patterns, clusteredIDs := c.validateAndBuildPatternsWithEvidence(
		workspace,
		payload.Clusters,
		successfulTasks,
		evidenceTasks,
		existing,
		minSuccessRatio,
	)
	return patterns, clusteredIDs, nil
}

func buildFallbackPatternsWithEvidence(
	ctx context.Context,
	fallback PatternClusterer,
	workspace string,
	successfulTasks []LearningRecord,
	evidenceTasks []LearningRecord,
	existing []LearningRecord,
	minSuccessRatio float64,
) ([]LearningRecord, []string, error) {
	if fallback == nil {
		fallback = NewHeuristicPatternClusterer(0, nil)
	}
	if clusterer, ok := fallback.(evidencePatternClusterer); ok {
		return clusterer.BuildPatternsWithEvidence(ctx, workspace, successfulTasks, evidenceTasks, existing, minSuccessRatio)
	}
	patterns, _, err := fallback.BuildPatterns(ctx, workspace, successfulTasks, existing)
	if err != nil || len(patterns) == 0 {
		return patterns, nil, err
	}
	if len(evidenceTasks) == 0 {
		evidenceTasks = successfulTasks
	}

	successByID := make(map[string]LearningRecord, len(successfulTasks))
	for _, task := range successfulTasks {
		successByID[task.ID] = task
	}
	evidenceByKey := make(map[string][]LearningRecord)
	for _, task := range evidenceTasks {
		if task.WorkspaceID != workspace {
			continue
		}
		key := heuristicClusterKey(task)
		if key == "" {
			continue
		}
		evidenceByKey[key] = append(evidenceByKey[key], task)
	}

	filteredPatterns := make([]LearningRecord, 0, len(patterns))
	clusteredIDs := make([]string, 0)
	for _, pattern := range patterns {
		keys := make(map[string]struct{})
		for _, id := range pattern.TaskRecordIDs {
			task, ok := successByID[id]
			if !ok {
				continue
			}
			key := heuristicClusterKey(task)
			if key == "" {
				continue
			}
			keys[key] = struct{}{}
		}

		clusterEvidenceByID := make(map[string]LearningRecord)
		for key := range keys {
			for _, task := range evidenceByKey[key] {
				clusterEvidenceByID[task.ID] = task
			}
		}
		if len(clusterEvidenceByID) == 0 {
			for _, id := range pattern.TaskRecordIDs {
				if task, ok := successByID[id]; ok {
					clusterEvidenceByID[task.ID] = task
				}
			}
		}
		if len(clusterEvidenceByID) == 0 {
			continue
		}

		successes := 0
		clusterEvidence := make([]LearningRecord, 0, len(clusterEvidenceByID))
		for _, task := range clusterEvidenceByID {
			clusterEvidence = append(clusterEvidence, task)
			if task.Success != nil && *task.Success {
				successes++
			}
		}
		sort.Slice(clusterEvidence, func(i, j int) bool {
			leftSuccess := clusterEvidence[i].Success != nil && *clusterEvidence[i].Success
			rightSuccess := clusterEvidence[j].Success != nil && *clusterEvidence[j].Success
			if leftSuccess != rightSuccess {
				return leftSuccess
			}
			return clusterEvidence[i].ID < clusterEvidence[j].ID
		})
		if successes == 0 {
			continue
		}
		if minSuccessRatio > 0 {
			ratio := float64(successes) / float64(len(clusterEvidence))
			if ratio < minSuccessRatio {
				continue
			}
		}

		ids := updatePatternEvidence(&pattern, clusterEvidence)
		filteredPatterns = append(filteredPatterns, pattern)
		clusteredIDs = append(clusteredIDs, ids...)
	}
	return filteredPatterns, appendUniqueStrings(nil, clusteredIDs...), nil
}

func (c *LLMPatternClusterer) validateAndBuildPatterns(
	workspace string,
	clusters []llmCluster,
	tasks []LearningRecord,
	existing []LearningRecord,
) ([]LearningRecord, []string) {
	taskByID := make(map[string]LearningRecord, len(tasks))
	for _, task := range tasks {
		taskByID[task.ID] = task
	}
	existingByLabel := patternsByLabel(existing, workspace)
	assigned := make(map[string]struct{}, len(tasks))
	patterns := make([]LearningRecord, 0, len(clusters))
	clusteredIDs := make([]string, 0)

	for _, cluster := range clusters {
		label := validSkillNameOrEmpty(cluster.Label)
		if label == "" {
			continue
		}
		clusterTasks := make([]LearningRecord, 0, len(cluster.TaskRecordIDs))
		for _, id := range cluster.TaskRecordIDs {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			if _, exists := assigned[id]; exists {
				continue
			}
			task, ok := taskByID[id]
			if !ok {
				continue
			}
			clusterTasks = append(clusterTasks, task)
			assigned[id] = struct{}{}
		}
		existingPattern, hasExisting := existingByLabel[label]
		if !hasExisting && len(clusterTasks) < c.minCount {
			continue
		}
		if len(clusterTasks) == 0 {
			continue
		}
		pattern := buildPatternFromCluster(
			workspace,
			label,
			cluster.Summary,
			cluster.Reason,
			clusterTasks,
			existingPattern,
			c.now(),
		)
		patterns = append(patterns, pattern)
		clusteredIDs = append(clusteredIDs, collectRecordIDs(clusterTasks)...)
	}
	return patterns, clusteredIDs
}

func (c *LLMPatternClusterer) validateAndBuildPatternsWithEvidence(
	workspace string,
	clusters []llmCluster,
	successfulTasks []LearningRecord,
	evidenceTasks []LearningRecord,
	existing []LearningRecord,
	minSuccessRatio float64,
) ([]LearningRecord, []string) {
	return buildPatternsWithEvidence(workspace, clusters, successfulTasks, evidenceTasks, existing, minSuccessRatio, c.minCount, c.now())
}

func buildPatternsWithEvidence(
	workspace string, clusters []llmCluster, successfulTasks, evidenceTasks, existing []LearningRecord,
	minSuccessRatio float64, minCount int, now time.Time,
) ([]LearningRecord, []string) {
	evidenceByID := make(map[string]LearningRecord, len(evidenceTasks))
	for _, task := range evidenceTasks {
		evidenceByID[task.ID] = task
	}
	successfulByID := make(map[string]LearningRecord, len(successfulTasks))
	for _, task := range successfulTasks {
		successfulByID[task.ID] = task
	}
	existingByLabel := patternsByLabel(existing, workspace)
	assigned := make(map[string]struct{}, len(evidenceTasks))
	patterns := make([]LearningRecord, 0, len(clusters))
	clusteredIDs := make([]string, 0)

	for _, cluster := range clusters {
		label := validSkillNameOrEmpty(cluster.Label)
		if label == "" {
			continue
		}
		clusterEvidence := make([]LearningRecord, 0, len(cluster.TaskRecordIDs))
		clusterSuccesses := make([]LearningRecord, 0, len(cluster.TaskRecordIDs))
		for _, id := range cluster.TaskRecordIDs {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			if _, exists := assigned[id]; exists {
				continue
			}
			task, ok := evidenceByID[id]
			if !ok {
				continue
			}
			clusterEvidence = append(clusterEvidence, task)
			if successTask, ok := successfulByID[id]; ok {
				clusterSuccesses = append(clusterSuccesses, successTask)
			}
			assigned[id] = struct{}{}
		}
		existingPattern, hasExisting := existingByLabel[label]
		if len(clusterEvidence) == 0 {
			continue
		}
		if !hasExisting && (len(clusterSuccesses) < minCount ||
			float64(len(clusterSuccesses))/float64(len(clusterEvidence)) < minSuccessRatio) {
			continue
		}
		pattern := buildPatternFromCluster(
			workspace,
			label,
			cluster.Summary,
			cluster.Reason,
			clusterSuccesses,
			existingPattern,
			now,
		)
		known := updatePatternEvidence(&pattern, clusterEvidence)
		if len(known) == 0 {
			continue
		}
		if len(pattern.TaskRecordIDs) < minCount || pattern.SuccessRate < minSuccessRatio {
			pattern.Status = "pending"
		}
		clusteredIDs = append(clusteredIDs, known...)
		patterns = append(patterns, pattern)
	}
	for id := range evidenceByID {
		if _, included := assigned[id]; included {
			continue
		}
		// An omitted successful task can wait for the next batch. A
		// missing failure or unknown result can inflate the success ratio.
		if _, succeeded := successfulByID[id]; !succeeded {
			return nil, nil
		}
	}
	return patterns, clusteredIDs
}

func updatePatternEvidence(pattern *LearningRecord, evidence []LearningRecord) []string {
	var known []string
	for _, record := range evidence {
		if record.Success != nil {
			known = append(known, record.ID)
		}
	}
	pattern.EvidenceRecordIDs = appendUniqueStrings(pattern.EvidenceRecordIDs, pattern.TaskRecordIDs...)
	pattern.EvidenceRecordIDs = appendUniqueStrings(pattern.EvidenceRecordIDs, known...)
	pattern.EventCount = len(pattern.EvidenceRecordIDs)
	if pattern.EventCount > 0 {
		pattern.SuccessRate = float64(len(pattern.TaskRecordIDs)) / float64(pattern.EventCount)
	}
	return known
}

func parseLLMClusterResponse(content string) (llmClusterResponse, bool) {
	var payload llmClusterResponse
	if err := json.Unmarshal(modelJSON(content), &payload); err != nil {
		return llmClusterResponse{}, false
	}
	return payload, true
}
