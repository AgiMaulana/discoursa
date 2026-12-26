package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/campaigns"
	"github.com/AgiMaulana/discoursa/internal/reports"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- v3.4 Bindings: Brand Profiles, Report Templates, Unified Report Builder, Workspace Backup ---

func (a *App) ListBrandProfiles() ([]store.BrandProfile, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListBrandProfiles(a.currentWorkspaceID())
}

func (a *App) SaveBrandProfile(bp store.BrandProfile) (*store.BrandProfile, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(bp.LogoPath) != "" {
		mime, _, verr := reports.ValidateLogoFile(bp.LogoPath)
		if verr != nil {
			return nil, verr
		}
		bp.LogoMime = mime
	}
	bp.WorkspaceID = a.currentWorkspaceID()
	return st.SaveBrandProfile(bp)
}

func (a *App) SelectBrandLogo() (string, error) {
	if a.ctx == nil {
		return "", errors.New("desktop window context unavailable")
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Client Logo (PNG or JPEG, max 5MB)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Images (*.png;*.jpg;*.jpeg)", Pattern: "*.png;*.jpg;*.jpeg"},
		},
	})
}

func (a *App) ListReportTemplates() ([]store.ReportTemplate, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListReportTemplates(a.currentWorkspaceID())
}

func (a *App) SaveReportTemplate(rt store.ReportTemplate) (*store.ReportTemplate, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	rt.WorkspaceID = a.currentWorkspaceID()
	return st.SaveReportTemplate(rt)
}

func (a *App) ListSavedReports() ([]store.SavedReport, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListSavedReports(a.currentWorkspaceID())
}

// BuildReportRequest constructs a unified ReportData preview and optionally persists it.
type BuildReportRequest struct {
	ReportType       string   `json:"report_type"`
	Title            string   `json:"title"`
	Subtitle         string   `json:"subtitle,omitempty"`
	CampaignID       string   `json:"campaign_id,omitempty"`
	TemplateID       string   `json:"template_id,omitempty"`
	BrandProfileID   string   `json:"brand_profile_id,omitempty"`
	SnapshotIDs      []string `json:"snapshot_ids"`
	BaselineSnapIDs  []string `json:"baseline_snapshot_ids,omitempty"`
	Sections         []string `json:"sections,omitempty"`
	ExecutiveSummary []string `json:"executive_summary,omitempty"`
	Notes            string   `json:"notes,omitempty"`
	Anonymize        bool     `json:"anonymize"`
	BrandHandle      string   `json:"brand_handle,omitempty"`
}

func (a *App) BuildReportPreview(req BuildReportRequest) (reports.ReportData, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return reports.ReportData{}, err
	}
	wsID := a.currentWorkspaceID()
	ws, err := st.GetWorkspace(wsID)
	if err != nil {
		return reports.ReportData{}, err
	}

	reqSnapshotIDs := req.SnapshotIDs
	comments, _, scopeInfo, err := a.resolveScopedComments(st, wsID, reqSnapshotIDs, req.CampaignID)
	if err != nil {
		return reports.ReportData{}, err
	}
	if len(req.SnapshotIDs) == 0 {
		req.SnapshotIDs = append([]string{}, scopeInfo.SnapshotIDs...)
	}
	baseC, _, _ := st.LoadDeduplicatedComments(wsID, req.BaselineSnapIDs)

	sum := analytics.ComputeAudienceSummary(comments, baseC, req.BrandHandle)
	inputs, _ := a.buildCampaignGroupInputs(CampaignEvalRequest{
		CampaignID:  req.CampaignID,
		SnapshotIDs: req.SnapshotIDs,
		BrandHandle: req.BrandHandle,
	})
	strat := campaigns.EvaluateCampaignGroups(inputs, req.BrandHandle)

	var brand store.BrandProfile
	if profiles, perr := st.ListBrandProfiles(wsID); perr == nil && len(profiles) > 0 {
		brand = profiles[0]
		for _, p := range profiles {
			if req.BrandProfileID != "" && p.ID == req.BrandProfileID {
				brand = p
				break
			}
		}
	}

	var creatorEng *analytics.CreatorEngagementReport
	var superfans *analytics.SuperfanReport
	if req.ReportType == "creator_media_kit" {
		posts, _ := st.ListPosts(wsID)
		bms, _ := st.ListBusinessMetrics(wsID, "")
		metricInputs := make([]analytics.CreatorMetricInput, 0, len(bms))
		for _, m := range bms {
			metricInputs = append(metricInputs, analytics.CreatorMetricInput{
				PostShortcode: m.PostShortcode,
				MetricName:    m.MetricName,
				Value:         m.Value,
			})
		}
		handle := a.resolveWorkspaceBrandHandle(st, wsID, req.BrandHandle)
		eng := analytics.AnalyzeCreatorEngagement(comments, buildCreatorPostInputs(posts), metricInputs, handle)
		creatorEng = &eng
		order := make([]string, 0, len(posts))
		for _, p := range posts {
			if p.Shortcode != "" {
				order = append(order, p.Shortcode)
			}
		}
		sf := analytics.AnalyzeSuperfansAndRetention(comments, order)
		superfans = &sf
	}

	return reports.BuildReportData(reports.BuildInput{
		Scope:             &scopeInfo,
		ReportType:        req.ReportType,
		Title:             req.Title,
		Subtitle:          req.Subtitle,
		WorkspaceName:     ws.Name,
		DatasetIDs:        req.SnapshotIDs,
		Sections:          req.Sections,
		Anonymize:         req.Anonymize,
		Brand:             brand,
		ExecutiveSummary:  req.ExecutiveSummary,
		Notes:             req.Notes,
		Summary:           sum,
		Overlap:           strat.Overlap,
		Strategy:          strat,
		CreatorEngagement: creatorEng,
		Superfans:         superfans,
		Comments:          comments,
	}), nil
}

// SaveAndExportReport saves a frozen report instance to SQLite and exports PDF/PPTX/XLSX/CSV.
type SaveExportReportRequest struct {
	Report     reports.ReportData `json:"report"`
	CampaignID string             `json:"campaign_id,omitempty"`
	TemplateID string             `json:"template_id,omitempty"`
	Formats    []string           `json:"formats"`
	OutputDir  string             `json:"output_dir"`
}

type SaveExportReportResponse struct {
	SavedReport *store.SavedReport     `json:"saved_report"`
	Manifest    reports.ExportManifest `json:"manifest"`
}

func (a *App) SaveAndExportReport(req SaveExportReportRequest) (SaveExportReportResponse, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return SaveExportReportResponse{}, err
	}
	dir := strings.TrimSpace(req.OutputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}

	manifest, expErr := reports.ExportReportBundle(req.Report, dir, req.Formats)

	payloadBytes, _ := json.Marshal(req.Report)
	manifestMap := map[string]any{}
	if mb, merr := json.Marshal(manifest); merr == nil {
		_ = json.Unmarshal(mb, &manifestMap)
	}

	saved, serr := st.SaveReport(store.SavedReport{
		WorkspaceID:    a.currentWorkspaceID(),
		CampaignID:     req.CampaignID,
		TemplateID:     req.TemplateID,
		BrandProfileID: req.Report.Brand.ID,
		ReportType:     req.Report.ReportType,
		Title:          req.Report.Title,
		DatasetIDs:     req.Report.DatasetIDs,
		MetricVersion:  req.Report.MetricVersion,
		PayloadJSON:    string(payloadBytes),
		ExportManifest: manifestMap,
	})
	if serr != nil {
		return SaveExportReportResponse{Manifest: manifest}, serr
	}
	return SaveExportReportResponse{SavedReport: saved, Manifest: manifest}, expErr
}

// ReexportSavedReport re-exports a previously frozen SavedReport without recomputing against changed datasets.
func (a *App) ReexportSavedReport(reportID string, formats []string, outputDir string) (reports.ExportManifest, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return reports.ExportManifest{}, err
	}
	saved, err := st.GetSavedReport(a.currentWorkspaceID(), reportID)
	if err != nil {
		return reports.ExportManifest{}, err
	}
	var rep reports.ReportData
	if err := json.Unmarshal([]byte(saved.PayloadJSON), &rep); err != nil {
		return reports.ExportManifest{}, fmt.Errorf("corrupt saved report payload: %w", err)
	}
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}
	return reports.ExportReportBundle(rep, dir, formats)
}

// ExportWorkspaceBackup writes a full portable JSON backup of the active workspace (excluding secrets).
func (a *App) ExportWorkspaceBackup(outputDir string) (string, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return "", err
	}
	wsID := a.currentWorkspaceID()
	data, err := st.ExportWorkspaceBackup(wsID)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(dir, fmt.Sprintf("ig_workspace_backup_%s_%s.json", sanitizeFilenamePart(wsID), time.Now().Format("20060102_150405")))
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return "", err
	}
	return target, nil
}
