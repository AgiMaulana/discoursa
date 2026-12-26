package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/AgiMaulana/discoursa/internal/dashboard"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func buildWorkspaceCmd() *cobra.Command {
	wsCmd := &cobra.Command{
		Use:   "workspace",
		Short: "Manage workspaces, Creator/Brand profile mode, and workspace dashboards",
	}

	var dbPath string
	wsCmd.PersistentFlags().StringVar(&dbPath, "db", "", "Path to toolkit SQLite database (defaults to OS config dir)")

	// discoursa workspace list
	var listJSON bool
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List all workspaces and their profile modes (brand / creator)",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			list, err := st.ListWorkspaces(false)
			if err != nil {
				return err
			}
			if listJSON {
				return json.NewEncoder(os.Stdout).Encode(list)
			}
			for _, w := range list {
				handle := ""
				if w.BrandHandle != "" {
					handle = " (@" + w.BrandHandle + ")"
				}
				fmt.Printf("%-14s  [%-7s]  %s%s\n", w.ID, w.ProfileMode, w.Name, handle)
			}
			return nil
		},
	}
	listCmd.Flags().BoolVar(&listJSON, "json", false, "Emit JSON output")

	// discoursa workspace create <name>
	var (
		createHandle string
		createMode   string
		createJSON   bool
	)
	createCmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a new Brand or Content Creator workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			ws, err := st.SaveWorkspace(store.Workspace{
				Name:        args[0],
				BrandHandle: createHandle,
				ProfileMode: createMode,
			})
			if err != nil {
				return err
			}
			if createJSON {
				return json.NewEncoder(os.Stdout).Encode(ws)
			}
			fmt.Printf("Created workspace %s (%s) in %s mode.\n", ws.ID, ws.Name, ws.ProfileMode)
			return nil
		},
	}
	createCmd.Flags().StringVar(&createHandle, "handle", "", "Creator or brand @handle")
	createCmd.Flags().StringVar(&createMode, "mode", store.ProfileModeCreator, "Workspace mode: creator or brand")
	createCmd.Flags().BoolVar(&createJSON, "json", false, "Emit JSON output")

	// discoursa workspace mode <brand|creator>
	var (
		modeWSID string
		modeJSON bool
	)
	modeCmd := &cobra.Command{
		Use:   "mode <brand|creator>",
		Short: "Switch a workspace between brand and creator mode",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw := strings.ToLower(strings.TrimSpace(args[0]))
			if raw != store.ProfileModeBrand && raw != store.ProfileModeCreator {
				return fmt.Errorf("invalid mode %q: expected 'brand' or 'creator'", args[0])
			}
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			ws, err := st.UpdateWorkspaceProfileMode(modeWSID, raw)
			if err != nil {
				return err
			}
			if modeJSON {
				return json.NewEncoder(os.Stdout).Encode(ws)
			}
			fmt.Printf("Workspace %s (%s) is now in %s mode.\n", ws.ID, ws.Name, ws.ProfileMode)
			return nil
		},
	}
	modeCmd.Flags().StringVar(&modeWSID, "workspace", store.DefaultWorkspaceID, "Target workspace ID")
	modeCmd.Flags().BoolVar(&modeJSON, "json", false, "Emit JSON output")

	// discoursa workspace dashboard
	var (
		dashWSID string
		dashJSON bool
	)
	dashCmd := &cobra.Command{
		Use:   "dashboard",
		Short: "Inspect the workspace dashboard (Brand or Creator mode)",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			d, err := dashboard.BuildCommandDashboard(st, dashWSID, time.Now().UTC())
			if err != nil {
				return err
			}
			if dashJSON {
				return json.NewEncoder(os.Stdout).Encode(d)
			}
			fmt.Printf("%s [%s mode]\n", d.WorkspaceName, strings.ToUpper(d.ProfileMode))
			if d.ProfileMode == store.ProfileModeCreator && d.CreatorSummary != nil {
				cs := d.CreatorSummary
				fmt.Printf("%s\n%s\n", cs.Greeting, cs.Headline)
				fmt.Printf("Substantive: %.1f%% | Unanswered Questions: %d | Viewer Requests: %d | Praise: %d | Returning Superfans: %d | Fatigue Alerts: %d\n",
					cs.SubstantiveRatePct, cs.UnansweredQuestions, cs.ViewerRequestCount, cs.PraiseCount, cs.ReturningSuperfans, cs.FatigueAlertCount)
			} else {
				fmt.Printf("%s\n%s\n", d.InboxSummary.Greeting, d.DailyBrief.Headline)
				fmt.Printf("Snapshots: %d | Comments: %d | Unanswered Questions: %d\n",
					d.TotalSnapshots, d.TotalComments, d.InboxSummary.UnansweredQuestions)
			}
			return nil
		},
	}
	dashCmd.Flags().StringVar(&dashWSID, "workspace", store.DefaultWorkspaceID, "Target workspace ID")
	dashCmd.Flags().BoolVar(&dashJSON, "json", false, "Emit JSON output")

	wsCmd.AddCommand(listCmd, createCmd, modeCmd, dashCmd)
	return wsCmd
}
