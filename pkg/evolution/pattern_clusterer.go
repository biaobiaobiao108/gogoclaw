package evolution

import (
	"context"
	"sort"
	"time"
)

type PatternClusterer interface {
	BuildPatterns(
		ctx context.Context,
		workspace string,
		tasks []LearningRecord,
		existing []LearningRecord,
	) ([]LearningRecord, []string, error)
}

type evidencePatternClusterer interface {
	BuildPatternsWithEvidence(
		ctx context.Context,
		workspace string,
		successfulTasks []LearningRecord,
		evidenceTasks []LearningRecord,
		existing []LearningRecord,
		minSuccessRatio float64,
	) ([]LearningRecord, []string, error)
}

type HeuristicPatternClusterer struct {
	minCaseCount int
	now          func() time.Time
}

func NewHeuristicPatternClusterer(minCaseCount int, now func() time.Time) *HeuristicPatternClusterer {
	if minCaseCount <= 0 {
		minCaseCount = 3
	}
	if now == nil {
		now = time.Now
	}
	return &HeuristicPatternClusterer{minCaseCount: minCaseCount, now: now}
}

func (c *HeuristicPatternClusterer) BuildPatterns(
	_ context.Context,
	workspace string,
	tasks []LearningRecord,
	existing []LearningRecord,
) ([]LearningRecord, []string, error) {
	groups := make(map[string][]LearningRecord)
	keys := make([]string, 0)
	for _, task := range tasks {
		if task.WorkspaceID != workspace {
			continue
		}
		key := heuristicClusterKey(task)
		if key == "" {
			continue
		}
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], task)
	}
	sort.Strings(keys)

	existingByLabel := patternsByLabel(existing, workspace)
	patterns := make([]LearningRecord, 0, len(keys))
	clusteredIDs := make([]string, 0)
	for _, key := range keys {
		cluster := groups[key]
		label := heuristicClusterLabelForGroup(key, cluster)
		if label == "" {
			continue
		}
		existingPattern, hasExisting := existingByLabel[label]
		if !hasExisting && len(cluster) < c.minCaseCount {
			continue
		}
		pattern := buildPatternFromCluster(
			workspace,
			label,
			heuristicClusterSummary(label, cluster),
			"heuristic cluster by normalized task summary",
			cluster,
			existingPattern,
			c.now(),
		)
		patterns = append(patterns, pattern)
		clusteredIDs = append(clusteredIDs, collectRecordIDs(cluster)...)
	}
	return patterns, clusteredIDs, nil
}

func (c *HeuristicPatternClusterer) BuildPatternsWithEvidence(
	_ context.Context, workspace string, successful, evidence, existing []LearningRecord, ratio float64,
) ([]LearningRecord, []string, error) {
	clusters := localTaskClusters(workspace, evidence, heuristicClusterKey)
	patterns, ids := buildPatternsWithEvidence(workspace, clusters, successful, evidence, existing, ratio, c.minCaseCount, c.now())
	return patterns, ids, nil
}

func localTaskClusters(workspace string, evidence []LearningRecord, keyFor func(LearningRecord) string) []llmCluster {
	groups := make(map[string][]LearningRecord)
	var keys []string
	for _, task := range evidence {
		key := keyFor(task)
		if task.WorkspaceID != workspace || key == "" {
			continue
		}
		if len(groups[key]) == 0 {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], task)
	}
	sort.Strings(keys)
	var clusters []llmCluster
	for _, key := range keys {
		group := groups[key]
		label := heuristicClusterLabelForGroup(key, group)
		clusters = append(clusters, llmCluster{
			Label: label, Summary: heuristicClusterSummary(label, group),
			TaskRecordIDs: collectRecordIDs(group), Reason: "heuristic cluster by normalized task summary",
		})
	}
	return clusters
}
