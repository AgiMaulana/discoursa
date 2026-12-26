package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func buildCreatorCmd() *cobra.Command {
	creatorCmd := &cobra.Command{
		Use:   "creator",
		Short: "Content creator engagement analytics, Insights import, and audience intelligence",
	}

	var (
		dbPath string
		wsID   string
	)
	creatorCmd.PersistentFlags().StringVar(&dbPath, "db", "", "Path to toolkit SQLite database")
	creatorCmd.PersistentFlags().StringVar(&wsID, "workspace", store.DefaultWorkspaceID, "Target workspace ID")

	// discoursa creator import-metrics <csv_or_xlsx>
	var importJSON bool
	importMetricsCmd := &cobra.Command{
		Use:   "import-metrics <csv_or_xlsx>",
		Short: "Import creator Insights metrics (views, reach, saves, shares, watch_time_sec, follows_gained)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			res, err := importer.CommitBusinessMetricsImport(st, args[0], importer.BusinessMetricImportOptions{
				WorkspaceID: wsID,
			})
			if err != nil {
				return err
			}
			if importJSON {
				return json.NewEncoder(os.Stdout).Encode(res)
			}
			fmt.Printf("Imported %d creator metrics from %s (invalid: %d).\n",
				res.ImportedCount, res.Preview.SourceFile, res.Preview.InvalidRows)
			return nil
		},
	}
	importMetricsCmd.Flags().BoolVar(&importJSON, "json", false, "Emit JSON output")

	// discoursa creator engagement
	var (
		engHandle string
		engJSON   bool
	)
	engCmd := &cobra.Command{
		Use:   "engagement",
		Short: "Compute Conversation Depth, Insights efficiency, Creator Reply Impact, and Peak Activity Hours",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			ws, _ := st.GetWorkspace(wsID)
			if engHandle == "" && ws != nil {
				engHandle = ws.BrandHandle
			}
			snaps, err := st.ListSnapshots(wsID, "")
			if err != nil {
				return err
			}
			snapIDs := make([]string, 0, len(snaps))
			for _, s := range snaps {
				snapIDs = append(snapIDs, s.ID)
			}
			comments, _, err := st.LoadDeduplicatedComments(wsID, snapIDs)
			if err != nil {
				return err
			}
			posts, _ := st.ListPosts(wsID)
			postInputs := make([]analytics.CreatorPostInput, 0, len(posts))
			for _, p := range posts {
				postInputs = append(postInputs, analytics.CreatorPostInput{
					Shortcode:       p.Shortcode,
					Label:           p.Shortcode,
					Format:          p.Format,
					PublicLikeCount: p.PublicLikeCount,
					PublicViewCount: p.PublicViewCount,
					PublicPlayCount: p.PublicPlayCount,
				})
			}
			bms, _ := st.ListBusinessMetrics(wsID, "")
			metricInputs := make([]analytics.CreatorMetricInput, 0, len(bms))
			for _, m := range bms {
				metricInputs = append(metricInputs, analytics.CreatorMetricInput{
					PostShortcode: m.PostShortcode,
					MetricName:    m.MetricName,
					Value:         m.Value,
				})
			}
			rep := analytics.AnalyzeCreatorEngagement(comments, postInputs, metricInputs, engHandle)
			if engJSON {
				return json.NewEncoder(os.Stdout).Encode(rep)
			}
			fmt.Printf("Conversation Depth Score: %.1f/100 (%d comments across %d posts)\n",
				rep.ConversationDepthScore, rep.TotalComments, rep.TotalPosts)
			fmt.Printf("Substantive: %.1f%% | Reply Ratio: %.1f%% | Avg Length: %.1f chars\n",
				rep.SubstantiveRatePct, rep.ReplyRatioPct, rep.AvgCommentLength)
			if rep.Insights.TotalViews > 0 {
				fmt.Printf("Insights: %.0f views | %.0f saves (%.2f%%) | %.0f shares (%.2f%%) | %.2f comments/1K views\n",
					rep.Insights.TotalViews, rep.Insights.TotalSaves, rep.Insights.SaveRatePct,
					rep.Insights.TotalShares, rep.Insights.ShareRatePct, rep.Insights.CommentsPer1KViews)
			}
			fmt.Printf("Reply Impact: %s\n", rep.ReplyImpact.Insight)
			if len(rep.PeakActivityHours) > 0 {
				fmt.Printf("Peak Activity Window: %s (%d comments, %.1f%%)\n",
					rep.PeakActivityHours[0].Label, rep.PeakActivityHours[0].Count, rep.PeakActivityHours[0].SharePct)
			}
			return nil
		},
	}
	engCmd.Flags().StringVar(&engHandle, "handle", "", "Creator @handle override")
	engCmd.Flags().BoolVar(&engJSON, "json", false, "Emit JSON output")

	creatorCmd.AddCommand(importMetricsCmd, engCmd)
	return creatorCmd
}
