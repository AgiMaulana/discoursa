package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/campaigns"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- v3.3 Bindings: Campaigns, Creators/Competitors, Business Metrics, Strategy Evaluation ---

func (a *App) ListCampaigns(includeArchived bool) ([]store.Campaign, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListCampaigns(a.currentWorkspaceID(), includeArchived)
}

func (a *App) SaveCampaign(c store.Campaign) (*store.Campaign, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	c.WorkspaceID = a.currentWorkspaceID()
	return st.SaveCampaign(c)
}

func (a *App) DeleteCampaign(campaignID string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteCampaign(a.currentWorkspaceID(), campaignID)
}

func (a *App) ListCreators() ([]store.Creator, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListCreators(a.currentWorkspaceID())
}

func (a *App) SaveCreator(c store.Creator) (*store.Creator, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	c.WorkspaceID = a.currentWorkspaceID()
	return st.SaveCreator(c)
}

func (a *App) DeleteCreator(creatorID string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteCreator(a.currentWorkspaceID(), creatorID)
}

func (a *App) ListCampaignPosts(campaignID string) ([]store.CampaignPost, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListCampaignPosts(a.currentWorkspaceID(), campaignID)
}

func (a *App) SaveCampaignPost(cp store.CampaignPost) (*store.CampaignPost, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	cp.WorkspaceID = a.currentWorkspaceID()
	return st.SaveCampaignPost(cp)
}

func (a *App) ListBusinessMetrics(campaignID string) ([]store.BusinessMetric, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListBusinessMetrics(a.currentWorkspaceID(), campaignID)
}

func (a *App) SaveBusinessMetric(m store.BusinessMetric) (*store.BusinessMetric, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	m.WorkspaceID = a.currentWorkspaceID()
	return st.SaveBusinessMetric(m)
}

func (a *App) DeleteBusinessMetric(metricID string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteBusinessMetric(a.currentWorkspaceID(), metricID)
}

func (a *App) ListWorkspacePosts() ([]store.Post, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListPosts(a.currentWorkspaceID())
}

// CampaignEvalRequest evaluates creator/competitor groups and KOL cost efficiency across selected snapshots.
type CampaignEvalRequest struct {
	CampaignID  string   `json:"campaign_id,omitempty"`
	SnapshotIDs []string `json:"snapshot_ids"`
	BrandHandle string   `json:"brand_handle,omitempty"`
}

func (a *App) buildCampaignGroupInputs(req CampaignEvalRequest) ([]campaigns.GroupInput, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()

	if len(req.SnapshotIDs) == 0 {
		snaps, serr := st.ListSnapshots(wsID, req.CampaignID)
		if serr != nil {
			return nil, serr
		}
		for _, s := range snaps {
			req.SnapshotIDs = append(req.SnapshotIDs, s.ID)
		}
	}
	comments, snaps, err := st.LoadDeduplicatedComments(wsID, req.SnapshotIDs)
	if err != nil {
		return nil, err
	}

	posts, _ := st.ListPosts(wsID)
	postBySC := map[string]store.Post{}
	for _, p := range posts {
		postBySC[p.Shortcode] = p
	}
	cposts, _ := st.ListCampaignPosts(wsID, req.CampaignID)
	cpBySC := map[string]store.CampaignPost{}
	for _, cp := range cposts {
		cpBySC[cp.Shortcode] = cp
	}
	metrics, _ := st.ListBusinessMetrics(wsID, req.CampaignID)

	// Group comments by creator/group label -> post author -> snapshot label -> shortcode
	type acc struct {
		id       string
		name     string
		role     string
		comments []models.Comment
		postSet  map[string]bool
		posts    []store.Post
		cmaps    []store.CampaignPost
	}
	groupsMap := map[string]*acc{}
	var order []string

	snapLabelBySC := map[string]string{}
	for _, s := range snaps {
		if s.Shortcode != "" && snapLabelBySC[s.Shortcode] == "" {
			snapLabelBySC[s.Shortcode] = s.Label
		}
	}

	for _, c := range comments {
		sc := c.PostShortcode
		if sc == "" {
			sc = "unassigned"
		}
		cp := cpBySC[sc]
		p := postBySC[sc]

		groupName := strings.TrimSpace(cp.GroupName)
		if groupName == "" {
			groupName = strings.TrimSpace(cp.CreatorLabel)
		}
		if groupName == "" && strings.TrimSpace(p.AuthorHandle) != "" {
			groupName = "@" + p.AuthorHandle
		}
		if groupName == "" && snapLabelBySC[sc] != "" {
			groupName = snapLabelBySC[sc]
		}
		if groupName == "" {
			groupName = sc
		}
		role := cp.Role
		if role == "" {
			role = "creator"
		}
		key := strings.ToLower(groupName)
		g, ok := groupsMap[key]
		if !ok {
			g = &acc{id: key, name: groupName, role: role, postSet: map[string]bool{}}
			groupsMap[key] = g
			order = append(order, key)
		}
		g.comments = append(g.comments, c)
		if !g.postSet[sc] {
			g.postSet[sc] = true
			if p.Shortcode != "" {
				g.posts = append(g.posts, p)
			}
			if cp.Shortcode != "" {
				g.cmaps = append(g.cmaps, cp)
			}
		}
	}

	inputs := make([]campaigns.GroupInput, 0, len(order))
	for _, key := range order {
		g := groupsMap[key]
		// Attach metrics matching this group's creator label or any of its post shortcodes
		var gMetrics []store.BusinessMetric
		for _, m := range metrics {
			matched := false
			if m.PostShortcode != "" && g.postSet[m.PostShortcode] {
				matched = true
			} else if m.CreatorLabel != "" {
				normM := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(m.CreatorLabel), "@"))
				normG := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(g.name), "@"))
				if normM == normG {
					matched = true
				}
			}
			if matched {
				gMetrics = append(gMetrics, m)
			}
		}
		inputs = append(inputs, campaigns.GroupInput{
			GroupID:     g.id,
			GroupName:   g.name,
			Role:        g.role,
			Posts:       g.posts,
			CampaignMap: g.cmaps,
			Comments:    g.comments,
			Metrics:     gMetrics,
		})
	}
	return inputs, nil
}

// EvaluateCampaignStrategy runs creator/competitor comparisons, content performance, and KOL cost efficiency.
func (a *App) EvaluateCampaignStrategy(req CampaignEvalRequest) (campaigns.CampaignStrategyReport, error) {
	inputs, err := a.buildCampaignGroupInputs(req)
	if err != nil {
		return campaigns.CampaignStrategyReport{}, err
	}
	rep := campaigns.EvaluateCampaignGroups(inputs, req.BrandHandle)
	st, serr := a.toolkitStore()
	if serr == nil {
		_, _, info, rerr := a.resolveScopedComments(st, a.currentWorkspaceID(), req.SnapshotIDs, strings.TrimSpace(req.CampaignID))
		if rerr == nil {
			rep.Scope = &info
		}
	}
	return rep, nil
}

// ExportCampaignStrategy exports the reconciled Campaigns comparison workbook (XLSX).
func (a *App) ExportCampaignStrategy(req CampaignEvalRequest, outputDir string) (string, error) {
	rep, err := a.EvaluateCampaignStrategy(req)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}
	target := filepath.Join(dir, fmt.Sprintf("ig_campaign_strategy_%s.xlsx", time.Now().Format("20060102_150405")))
	return campaigns.ExportCampaignStrategyWorkbook(rep, target)
}

// CompareHistoricalBenchmarks compares current snapshot IDs vs an explicit historical baseline snapshot set.
func (a *App) CompareHistoricalBenchmarks(currentSnapIDs, baselineSnapIDs []string, brandHandle string) ([]campaigns.BenchmarkMetricDelta, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()
	curC, _, err := st.LoadDeduplicatedComments(wsID, currentSnapIDs)
	if err != nil {
		return nil, err
	}
	curSum := analytics.ComputeAudienceSummary(curC, nil, brandHandle)
	var basePtr *analytics.AudienceSummary
	if len(baselineSnapIDs) > 0 {
		baseC, _, berr := st.LoadDeduplicatedComments(wsID, baselineSnapIDs)
		if berr == nil && len(baseC) > 0 {
			bs := analytics.ComputeAudienceSummary(baseC, nil, brandHandle)
			basePtr = &bs
		}
	}
	return campaigns.ComputeBenchmarkDelta(curSum, basePtr), nil
}

func (a *App) SaveComparisonConfig(cc store.ComparisonConfig) (*store.ComparisonConfig, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	cc.WorkspaceID = a.currentWorkspaceID()
	return st.SaveComparisonConfig(cc)
}

func (a *App) ListComparisonConfigs() ([]store.ComparisonConfig, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListComparisonConfigs(a.currentWorkspaceID())
}
