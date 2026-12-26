package importer

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/store"
)

// BusinessMetricColumnMap maps logical business metric columns to CSV/XLSX headers.
type BusinessMetricColumnMap struct {
	CampaignID       string `json:"campaign_id,omitempty"`
	CreatorLabel     string `json:"creator_label,omitempty"`
	PostShortcode    string `json:"post_shortcode,omitempty"`
	CollaborationID  string `json:"collaboration_id,omitempty"`
	MetricName       string `json:"metric_name,omitempty"`
	Value            string `json:"value,omitempty"`
	Currency         string `json:"currency,omitempty"`
	Unit             string `json:"unit,omitempty"`
	PeriodStart      string `json:"period_start,omitempty"`
	PeriodEnd        string `json:"period_end,omitempty"`
	AttributionScope string `json:"attribution_scope,omitempty"`
	CoverageNote     string `json:"coverage_note,omitempty"`
}

// BusinessMetricImportOptions configures business metrics preview and commit.
type BusinessMetricImportOptions struct {
	WorkspaceID     string                  `json:"workspace_id"`
	CampaignID      string                  `json:"campaign_id,omitempty"`
	DefaultCurrency string                  `json:"default_currency,omitempty"`
	ReplaceExisting bool                    `json:"replace_existing,omitempty"`
	ColumnMap       BusinessMetricColumnMap `json:"column_map,omitempty"`
}

// BusinessMetricImportPreview summarizes validation prior to commit.
type BusinessMetricImportPreview struct {
	SourceFile        string                  `json:"source_file"`
	SourceFingerprint string                  `json:"source_fingerprint"`
	Headers           []string                `json:"headers,omitempty"`
	SuggestedMap      BusinessMetricColumnMap `json:"suggested_map"`
	TotalRows         int                     `json:"total_rows"`
	AcceptedRows      int                     `json:"accepted_rows"`
	InvalidRows       int                     `json:"invalid_rows"`
	UnmatchedCreators []string                `json:"unmatched_creators,omitempty"`
	CurrenciesFound   []string                `json:"currencies_found,omitempty"`
	Warnings          []string                `json:"warnings,omitempty"`
	Issues            []RowIssue              `json:"issues,omitempty"`
	SampleMetrics     []store.BusinessMetric  `json:"sample_metrics,omitempty"`
	acceptedMetrics   []store.BusinessMetric
}

// BusinessMetricCommitResult reports persisted business metrics.
type BusinessMetricCommitResult struct {
	Preview       BusinessMetricImportPreview `json:"preview"`
	ImportedCount int                         `json:"imported_count"`
}

var forbiddenSecretHeaders = []string{"api_key", "apikey", "secret", "password", "sessionid", "access_token", "token"}

var validMetricAliases = map[string]string{
	"fee":                "collaboration_fee",
	"creator_fee":        "collaboration_fee",
	"kol_fee":            "collaboration_fee",
	"collaboration_fee":  "collaboration_fee",
	"spend":              "campaign_spend",
	"campaign_spend":     "campaign_spend",
	"ad_spend":           "ad_spend",
	"cost":               "campaign_spend",
	"reach":                      "reach",
	"impressions":                "impressions",
	"views":                      "views",
	"plays":                      "views",
	"video_views":                "views",
	"likes":                      "likes",
	"post_likes":                 "likes",
	"comments":                   "comments",
	"total_comments":             "comments",
	"replies":                    "replies",
	"saves":                      "saves",
	"saved":                      "saves",
	"bookmarks":                  "saves",
	"shares":                     "shares",
	"shared":                     "shares",
	"sends":                      "shares",
	"watch_time":                 "watch_time_sec",
	"watch_time_sec":             "watch_time_sec",
	"watch_time_seconds":         "watch_time_sec",
	"avg_watch_time":             "watch_time_sec",
	"avg_watch_pct":              "avg_watch_pct",
	"average_percentage_viewed":  "avg_watch_pct",
	"retention_pct":              "avg_watch_pct",
	"completion_rate":            "avg_watch_pct",
	"profile_visits":             "profile_visits",
	"profile_views":              "profile_visits",
	"follows":                    "follows_gained",
	"follows_gained":             "follows_gained",
	"new_followers":              "follows_gained",
	"subscribers_gained":         "follows_gained",
	"non_follower_reach":         "non_follower_reach",
	"non_followers_reach":        "non_follower_reach",
	"clicks":                     "clicks",
	"conversions":        "conversions",
	"orders":             "conversions",
	"sales":              "sales",
	"revenue":            "attributed_revenue",
	"attributed_revenue": "attributed_revenue",
	"gmv":                "attributed_revenue",
}

func autoDetectBusinessMetricMap(headers []string) BusinessMetricColumnMap {
	norm := make(map[string]string, len(headers))
	for _, h := range headers {
		clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "\ufeff")
		norm[clean] = h
	}
	pick := func(candidates ...string) string {
		for _, c := range candidates {
			if orig, ok := norm[c]; ok {
				return orig
			}
		}
		return ""
	}
	return BusinessMetricColumnMap{
		CampaignID:       pick("campaign_id", "campaign"),
		CreatorLabel:     pick("creator", "creator_label", "kol", "influencer", "handle", "creator_handle"),
		PostShortcode:    pick("post_shortcode", "shortcode", "post", "video_id", "content_id", "media_id"),
		CollaborationID:  pick("collaboration_id", "deal_id", "collaboration", "contract_id"),
		MetricName:       pick("metric", "metric_name", "type", "kpi"),
		Value:            pick("value", "amount", "numeric_value", "total"),
		Currency:         pick("currency", "curr", "ccy"),
		Unit:             pick("unit", "units"),
		PeriodStart:      pick("period_start", "start_date", "from", "date"),
		PeriodEnd:        pick("period_end", "end_date", "to"),
		AttributionScope: pick("attribution_scope", "scope"),
		CoverageNote:     pick("coverage_note", "note", "notes", "source_note"),
	}
}

func mergeBusinessMetricMap(suggested, override BusinessMetricColumnMap) BusinessMetricColumnMap {
	m := suggested
	if override.CampaignID != "" {
		m.CampaignID = override.CampaignID
	}
	if override.CreatorLabel != "" {
		m.CreatorLabel = override.CreatorLabel
	}
	if override.PostShortcode != "" {
		m.PostShortcode = override.PostShortcode
	}
	if override.CollaborationID != "" {
		m.CollaborationID = override.CollaborationID
	}
	if override.MetricName != "" {
		m.MetricName = override.MetricName
	}
	if override.Value != "" {
		m.Value = override.Value
	}
	if override.Currency != "" {
		m.Currency = override.Currency
	}
	if override.Unit != "" {
		m.Unit = override.Unit
	}
	if override.PeriodStart != "" {
		m.PeriodStart = override.PeriodStart
	}
	if override.PeriodEnd != "" {
		m.PeriodEnd = override.PeriodEnd
	}
	if override.AttributionScope != "" {
		m.AttributionScope = override.AttributionScope
	}
	if override.CoverageNote != "" {
		m.CoverageNote = override.CoverageNote
	}
	return m
}

func parseMonetaryOrFloat(raw string) (float64, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, "", errors.New("empty value")
	}
	inferredCurrency := ""
	upper := strings.ToUpper(s)
	switch {
	case strings.HasPrefix(upper, "RP"):
		inferredCurrency = "IDR"
		s = strings.TrimSpace(s[2:])
	case strings.HasPrefix(upper, "IDR"):
		inferredCurrency = "IDR"
		s = strings.TrimSpace(s[3:])
	case strings.HasPrefix(s, "$"):
		inferredCurrency = "USD"
		s = strings.TrimSpace(s[1:])
	case strings.HasPrefix(upper, "USD"):
		inferredCurrency = "USD"
		s = strings.TrimSpace(s[3:])
	case strings.HasPrefix(s, "€"):
		inferredCurrency = "EUR"
		s = strings.TrimSpace(s[len("€"):])
	}
	s = strings.TrimLeft(s, ". ")
	// Handle thousand separators cleanly (e.g. "8,000,000" or "8.000.000")
	if strings.Count(s, ".") > 1 && !strings.Contains(s, ",") {
		s = strings.ReplaceAll(s, ".", "")
	} else {
		s = strings.ReplaceAll(s, ",", "")
	}
	val, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, inferredCurrency, fmt.Errorf("invalid numeric value %q", raw)
	}
	return val, inferredCurrency, nil
}

// PreviewBusinessMetricsImport validates a CSV or XLSX business metrics spreadsheet before saving.
func PreviewBusinessMetricsImport(st *store.Store, path string, opts BusinessMetricImportOptions) (BusinessMetricImportPreview, error) {
	fp, err := fileSHA256(path)
	if err != nil {
		return BusinessMetricImportPreview{}, fmt.Errorf("read metrics file: %w", err)
	}
	headers, rows, err := readTabularFile(path)
	if err != nil {
		return BusinessMetricImportPreview{}, err
	}

	preview := BusinessMetricImportPreview{
		SourceFile:        filepath.Base(path),
		SourceFingerprint: fp,
		Headers:           headers,
		TotalRows:         len(rows),
	}

	// Refuse spreadsheets containing credential/API token columns.
	for _, h := range headers {
		lh := strings.ToLower(strings.TrimSpace(h))
		for _, bad := range forbiddenSecretHeaders {
			if lh == bad || strings.Contains(lh, bad) {
				return preview, fmt.Errorf("refusing spreadsheet with sensitive column %q (never store API keys or tokens in spreadsheets)", h)
			}
		}
	}

	suggested := autoDetectBusinessMetricMap(headers)
	effMap := mergeBusinessMetricMap(suggested, opts.ColumnMap)
	preview.SuggestedMap = effMap

	if effMap.MetricName == "" || effMap.Value == "" {
		return preview, errors.New("business metrics import requires 'metric_name' and 'value' columns")
	}

	// Load existing creators in workspace to flag unmatched creator labels in preview.
	knownCreators := map[string]string{}
	if st != nil {
		if list, cerr := st.ListCreators(opts.WorkspaceID); cerr == nil {
			for _, cr := range list {
				if cr.Handle != "" {
					knownCreators[strings.ToLower(cr.Handle)] = cr.ID
				}
				if cr.DisplayLabel != "" {
					knownCreators[strings.ToLower(cr.DisplayLabel)] = cr.ID
				}
			}
		}
	}

	colIdx := make(map[string]int, len(headers))
	for i, h := range headers {
		colIdx[h] = i
	}
	getCol := func(row []string, header string) string {
		if header == "" {
			return ""
		}
		idx, ok := colIdx[header]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	currencies := map[string]bool{}
	unmatchedSet := map[string]bool{}
	accepted := make([]store.BusinessMetric, 0, len(rows))

	for i, row := range rows {
		rowNum := i + 2
		rawMetric := strings.ToLower(strings.TrimSpace(getCol(row, effMap.MetricName)))
		if rawMetric == "" {
			preview.InvalidRows++
			preview.Issues = append(preview.Issues, RowIssue{Row: rowNum, Status: "invalid", Reason: "missing metric_name"})
			continue
		}
		metricName := rawMetric
		if canon, ok := validMetricAliases[rawMetric]; ok {
			metricName = canon
		}

		val, inferredCur, perr := parseMonetaryOrFloat(getCol(row, effMap.Value))
		if perr != nil {
			preview.InvalidRows++
			preview.Issues = append(preview.Issues, RowIssue{Row: rowNum, Status: "invalid", Reason: perr.Error()})
			continue
		}
		if val < 0 {
			preview.InvalidRows++
			preview.Issues = append(preview.Issues, RowIssue{Row: rowNum, Status: "invalid", Reason: fmt.Sprintf("negative value %.2f rejected (spend/counts must be nonnegative)", val)})
			continue
		}

		cur := strings.ToUpper(strings.TrimSpace(getCol(row, effMap.Currency)))
		if cur == "" {
			cur = inferredCur
		}
		if cur == "" {
			cur = strings.ToUpper(strings.TrimSpace(opts.DefaultCurrency))
		}
		if cur != "" {
			currencies[cur] = true
		}

		creatorLabel := strings.TrimSpace(getCol(row, effMap.CreatorLabel))
		creatorID := ""
		if creatorLabel != "" {
			normKey := strings.ToLower(strings.TrimPrefix(creatorLabel, "@"))
			if cid, ok := knownCreators[normKey]; ok {
				creatorID = cid
			} else if cid, ok := knownCreators[strings.ToLower(creatorLabel)]; ok {
				creatorID = cid
			} else {
				unmatchedSet[creatorLabel] = true
			}
		}

		campID := strings.TrimSpace(getCol(row, effMap.CampaignID))
		if campID == "" {
			campID = opts.CampaignID
		}
		postSC := strings.TrimSpace(getCol(row, effMap.PostShortcode))
		collabID := strings.TrimSpace(getCol(row, effMap.CollaborationID))

		scope := strings.ToLower(strings.TrimSpace(getCol(row, effMap.AttributionScope)))
		if scope == "" {
			switch {
			case collabID != "":
				scope = "collaboration"
			case postSC != "":
				scope = "post"
			case creatorLabel != "":
				scope = "creator"
			default:
				scope = "campaign"
			}
		}

		accepted = append(accepted, store.BusinessMetric{
			WorkspaceID:       opts.WorkspaceID,
			CampaignID:        campID,
			CreatorID:         creatorID,
			CreatorLabel:      creatorLabel,
			PostShortcode:     postSC,
			CollaborationID:   collabID,
			MetricName:        metricName,
			Value:             val,
			Currency:          cur,
			Unit:              getCol(row, effMap.Unit),
			PeriodStart:       getCol(row, effMap.PeriodStart),
			PeriodEnd:         getCol(row, effMap.PeriodEnd),
			AttributionScope:  scope,
			SourceType:        "import",
			SourceFile:        filepath.Base(path),
			SourceFingerprint: fp,
			CoverageNote:      getCol(row, effMap.CoverageNote),
		})
	}

	for cur := range currencies {
		preview.CurrenciesFound = append(preview.CurrenciesFound, cur)
	}
	for u := range unmatchedSet {
		preview.UnmatchedCreators = append(preview.UnmatchedCreators, u)
	}
	if len(preview.CurrenciesFound) > 1 {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("Multiple currencies detected (%s): currency-mixed aggregates will display N/A without explicit conversion.", strings.Join(preview.CurrenciesFound, ", ")))
	}
	if len(preview.UnmatchedCreators) > 0 {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("%d creator label(s) do not match an existing registry entry and will be stored as unlinked labels.", len(preview.UnmatchedCreators)))
	}

	preview.AcceptedRows = len(accepted)
	sampleN := 10
	if len(accepted) < sampleN {
		sampleN = len(accepted)
	}
	preview.SampleMetrics = accepted[:sampleN]
	preview.acceptedMetrics = accepted
	return preview, nil
}

// CommitBusinessMetricsImport saves validated business metrics into SQLite.
// When opts.ReplaceExisting is true (recommended default), prior rows with the same file fingerprint are replaced atomically.
func CommitBusinessMetricsImport(st *store.Store, path string, opts BusinessMetricImportOptions) (BusinessMetricCommitResult, error) {
	if st == nil {
		return BusinessMetricCommitResult{}, errors.New("store is required")
	}
	preview, err := PreviewBusinessMetricsImport(st, path, opts)
	if err != nil {
		return BusinessMetricCommitResult{Preview: preview}, err
	}
	if preview.AcceptedRows == 0 {
		return BusinessMetricCommitResult{Preview: preview}, errors.New("no valid business metrics rows found to import")
	}

	if opts.ReplaceExisting {
		n, err := st.ReplaceBusinessMetricsByFingerprint(opts.WorkspaceID, preview.SourceFingerprint, preview.acceptedMetrics)
		if err != nil {
			return BusinessMetricCommitResult{Preview: preview}, err
		}
		return BusinessMetricCommitResult{Preview: preview, ImportedCount: n}, nil
	}

	for _, m := range preview.acceptedMetrics {
		if _, err := st.SaveBusinessMetric(m); err != nil {
			return BusinessMetricCommitResult{Preview: preview}, err
		}
	}
	return BusinessMetricCommitResult{Preview: preview, ImportedCount: len(preview.acceptedMetrics)}, nil
}
