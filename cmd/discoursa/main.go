package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/AgiMaulana/discoursa/internal/engine"
	"github.com/AgiMaulana/discoursa/internal/engine/xsource"
	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/monitor"
	"github.com/AgiMaulana/discoursa/internal/session"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// Build metadata injected via ldflags by GoReleaser.
var (
	version = "1.0.0"
	commit  = "none"
	date    = "unknown"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rootCmd := buildRootCmd()
	if err := rootCmd.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func buildRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:           "discoursa",
		Short:         "Local-first social media intelligence & comments scraper (API + System Chrome CDP)",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	rootCmd.AddCommand(
		buildScrapeCmd(),
		buildBatchCmd(),
		buildAnalyzeCmd(),
		buildAgentsCmd(),
		buildMonitorCmd(),
		buildWorkspaceCmd(),
		buildCreatorCmd(),
		buildLoginCmd(),
		buildStatusCmd(),
		buildLogoutCmd(),
		buildVersionCmd(),
	)

	return rootCmd
}

func buildScrapeCmd() *cobra.Command {
	var (
		limit          int
		outputPath     string
		formatsRaw     string
		includeReplies bool
		engineFlag     string
		platformFlag   string
		sessionPath    string
		headed         bool
		delayMin       float64
		delayMax       float64
		concurrency    int
		proxyURL       string
		jsonOutput     bool
		anonymize      bool
	)

	cmd := &cobra.Command{
		Use:   "scrape <post_or_video_url>",
		Short: "Scrape comments/replies from an Instagram post/reel, YouTube video/Short, X post, TikTok video/photo, or Threads post",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			formats, err := exporter.ParseFormats(formatsRaw)
			if err != nil {
				return err
			}

			cfg := models.ScrapeConfig{
				PostURL:        args[0],
				Platform:       models.Platform(strings.ToLower(strings.TrimSpace(platformFlag))),
				Limit:          limit,
				IncludeReplies: includeReplies,
				Engine:         models.EngineType(strings.ToLower(strings.TrimSpace(engineFlag))),
				SessionPath:    sessionPath,
				Headed:         headed,
				DelayMin:       time.Duration(delayMin * float64(time.Second)),
				DelayMax:       time.Duration(delayMax * float64(time.Second)),
				MaxRetries:     4,
				Concurrency:    concurrency,
				Timeout:        30 * time.Second,
				Proxy:          proxyURL,
			}

			enc := json.NewEncoder(os.Stdout)
			var onProgress models.ProgressFunc
			if jsonOutput {
				onProgress = func(ev models.ProgressEvent) {
					_ = enc.Encode(map[string]any{
						"type":           "progress",
						"scraped_count":  ev.ScrapedCount,
						"total_reported": ev.TotalReported,
						"stage":          ev.Stage,
					})
				}
			} else {
				onProgress = func(ev models.ProgressEvent) {
					if ev.TotalReported > 0 {
						fmt.Fprintf(os.Stderr, "\rScraping [%s]: %d / ~%d comments...", ev.Stage, ev.ScrapedCount, ev.TotalReported)
					} else {
						fmt.Fprintf(os.Stderr, "\rScraping [%s]: %d comments...", ev.Stage, ev.ScrapedCount)
					}
				}
			}

			result, err := engine.Scrape(cmd.Context(), cfg, nil, onProgress)
			if !jsonOutput {
				fmt.Fprintln(os.Stderr)
			}
			if err != nil {
				var authErr *engine.AuthenticationError
				var rateErr *engine.RateLimitError
				switch {
				case errors.Is(err, context.Canceled):
					return errors.New("scrape cancelled")
				case errors.As(err, &authErr):
					return fmt.Errorf("authentication required: %s", authErr.Msg)
				case errors.As(err, &rateErr):
					return fmt.Errorf("rate limited: %s", rateErr.Msg)
				default:
					return err
				}
			}

			written, err := exporter.ExportResultWithOptions(result, outputPath, formats, exporter.ExportOptions{
				Anonymize: anonymize,
			})
			if err != nil {
				return fmt.Errorf("export failed: %w", err)
			}

			if jsonOutput {
				return enc.Encode(map[string]any{
					"type":     "result",
					"metadata": result.Metadata(),
					"files":    written,
				})
			}

			meta := result.Metadata()
			fmt.Printf("Done! Scraped %d comments (%d replies, %d unique users) in %.2fs using %s engine.\n",
				meta.ScrapedCount, meta.ReplyCount, meta.UniqueUsers, meta.ElapsedSeconds, meta.EngineUsed)
			for _, w := range meta.Warnings {
				fmt.Fprintf(os.Stderr, "Warning: %s\n", w)
			}
			for _, p := range written {
				fmt.Printf("Saved: %s\n", p)
			}
			return nil
		},
	}

	cmd.Flags().IntVarP(&limit, "limit", "l", 100, "Maximum comments to collect (0 = unlimited)")
	cmd.Flags().StringVarP(&outputPath, "output", "o", "output/comments.xlsx", "Output file path (format inferred from extension)")
	cmd.Flags().StringVarP(&formatsRaw, "formats", "f", "", "Comma-separated export formats: xlsx,csv,json,jsonl")
	cmd.Flags().BoolVar(&includeReplies, "include-replies", false, "Fetch threaded child replies concurrently")
	cmd.Flags().StringVar(&platformFlag, "platform", "auto", "Source platform: auto, instagram, youtube, x, tiktok, or threads")
	cmd.Flags().StringVar(&engineFlag, "engine", "auto", "Scraping engine: auto, api, or browser")
	cmd.Flags().StringVar(&sessionPath, "session", "", "Path to saved session JSON file (defaults to OS config dir)")
	cmd.Flags().BoolVar(&headed, "headed", false, "Show browser window when using browser engine")
	cmd.Flags().Float64Var(&delayMin, "delay-min", 0.6, "Minimum jitter delay in seconds between pages")
	cmd.Flags().Float64Var(&delayMax, "delay-max", 1.4, "Maximum jitter delay in seconds between pages")
	cmd.Flags().IntVar(&concurrency, "concurrency", 3, "Concurrent reply thread fetches in API mode")
	cmd.Flags().StringVar(&proxyURL, "proxy", "", "Optional HTTP/SOCKS5 proxy URL")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Emit NDJSON progress and final result to stdout")
	cmd.Flags().BoolVar(&anonymize, "anonymize", false, "Replace usernames, full names, user IDs, and known @mentions with pseudonyms (user_001, ...)")

	return cmd
}

func loadBatchURLs(args []string, fromFile string) ([]string, error) {
	var raw []string
	if strings.TrimSpace(fromFile) != "" {
		data, err := os.ReadFile(fromFile)
		if err != nil {
			return nil, fmt.Errorf("read urls file: %w", err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			raw = append(raw, line)
		}
	}
	for _, a := range args {
		if strings.TrimSpace(a) != "" {
			raw = append(raw, strings.TrimSpace(a))
		}
	}
	if len(raw) == 0 {
		return nil, errors.New("provide one or more Instagram URLs/shortcodes as arguments or via --file")
	}
	return raw, nil
}

func buildBatchCmd() *cobra.Command {
	var (
		campaignName   string
		urlsFile       string
		limit          int
		outputPath     string
		formatsRaw     string
		includeReplies bool
		engineFlag     string
		platformFlag   string
		sessionPath    string
		headed         bool
		delayMin       float64
		delayMax       float64
		delayBetween   float64
		concurrency    int
		proxyURL       string
		jsonOutput     bool
		anonymize      bool
	)

	cmd := &cobra.Command{
		Use:   "batch [post_url_or_id ...]",
		Short: "Scrape multiple Instagram, YouTube, X, TikTok, or Threads posts into a combined Campaign Workbook",
		RunE: func(cmd *cobra.Command, args []string) error {
			urls, err := loadBatchURLs(args, urlsFile)
			if err != nil {
				return err
			}
			formats, err := exporter.ParseFormats(formatsRaw)
			if err != nil {
				return err
			}

			start := time.Now()
			campaign := &exporter.CampaignResult{
				CampaignName: campaignName,
				CreatedAt:    time.Now().UTC().Format(time.RFC3339),
			}
			enc := json.NewEncoder(os.Stdout)

			for idx, rawURL := range urls {
				target, normErr := engine.ParseTarget(rawURL, models.Platform(strings.ToLower(strings.TrimSpace(platformFlag))))
				if normErr != nil {
					msg := fmt.Sprintf("invalid URL %q: %v", rawURL, normErr)
					campaign.Posts = append(campaign.Posts, exporter.PostSummary{
						PostURL: rawURL,
						Status:  "error",
						Error:   msg,
					})
					campaign.Warnings = append(campaign.Warnings, msg)
					continue
				}

				if !jsonOutput {
					fmt.Fprintf(os.Stderr, "[%d/%d] Scraping %s (%s)...\n", idx+1, len(urls), target.ID, target.Platform)
				}

				cfg := models.ScrapeConfig{
					PostURL:        target.CanonicalURL,
					Platform:       target.Platform,
					Limit:          limit,
					IncludeReplies: includeReplies,
					Engine:         models.EngineType(strings.ToLower(strings.TrimSpace(engineFlag))),
					SessionPath:    sessionPath,
					Headed:         headed,
					DelayMin:       time.Duration(delayMin * float64(time.Second)),
					DelayMax:       time.Duration(delayMax * float64(time.Second)),
					MaxRetries:     4,
					Concurrency:    concurrency,
					Timeout:        30 * time.Second,
					Proxy:          proxyURL,
				}

				res, scrapeErr := engine.Scrape(cmd.Context(), cfg, nil, nil)
				if scrapeErr != nil {
					if errors.Is(scrapeErr, context.Canceled) {
						return errors.New("batch scrape cancelled")
					}
					campaign.Posts = append(campaign.Posts, exporter.PostSummary{
						Shortcode: target.ID,
						PostURL:   target.CanonicalURL,
						Status:    "error",
						Error:     scrapeErr.Error(),
					})
					campaign.Warnings = append(campaign.Warnings, fmt.Sprintf("%s: %v", target.ID, scrapeErr))
				} else {
					campaign.Posts = append(campaign.Posts, exporter.ComputePostSummary(res))
					campaign.CombinedComments = append(campaign.CombinedComments, res.Comments...)
					campaign.Warnings = append(campaign.Warnings, res.Warnings...)
				}

				if idx < len(urls)-1 && delayBetween > 0 {
					select {
					case <-cmd.Context().Done():
						return errors.New("batch scrape cancelled")
					case <-time.After(time.Duration(delayBetween * float64(time.Second))):
					}
				}
			}

			campaign.ElapsedSeconds = time.Since(start).Seconds()
			written, err := exporter.ExportCampaign(campaign, outputPath, formats, exporter.ExportOptions{
				Anonymize: anonymize,
			})
			if err != nil {
				return fmt.Errorf("campaign export failed: %w", err)
			}

			if jsonOutput {
				return enc.Encode(map[string]any{
					"type":     "campaign_result",
					"campaign": campaign,
					"files":    written,
				})
			}

			fmt.Printf("Campaign complete! %d posts, %d total comments in %.1fs.\n",
				len(campaign.Posts), len(campaign.CombinedComments), campaign.ElapsedSeconds)
			for _, p := range written {
				fmt.Printf("Saved: %s\n", p)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&campaignName, "campaign", "Campaign Report", "Campaign name for workbook summary")
	cmd.Flags().StringVar(&urlsFile, "file", "", "Path to newline-separated file of Instagram URLs/shortcodes")
	cmd.Flags().IntVarP(&limit, "limit", "l", 100, "Maximum comments per post (0 = unlimited)")
	cmd.Flags().StringVarP(&outputPath, "output", "o", "output/campaign_comments.xlsx", "Output file path")
	cmd.Flags().StringVarP(&formatsRaw, "formats", "f", "", "Comma-separated export formats: xlsx,csv,json,jsonl")
	cmd.Flags().BoolVar(&includeReplies, "include-replies", false, "Fetch threaded child replies concurrently")
	cmd.Flags().StringVar(&platformFlag, "platform", "auto", "Source platform: auto, instagram, youtube, x, tiktok, or threads")
	cmd.Flags().StringVar(&engineFlag, "engine", "auto", "Scraping engine: auto, api, or browser")
	cmd.Flags().StringVar(&sessionPath, "session", "", "Path to saved session JSON file")
	cmd.Flags().BoolVar(&headed, "headed", false, "Show browser window when using browser engine")
	cmd.Flags().Float64Var(&delayMin, "delay-min", 0.6, "Minimum jitter delay in seconds between pages")
	cmd.Flags().Float64Var(&delayMax, "delay-max", 1.4, "Maximum jitter delay in seconds between pages")
	cmd.Flags().Float64Var(&delayBetween, "delay-between", 3.0, "Cooldown delay in seconds between posts")
	cmd.Flags().IntVar(&concurrency, "concurrency", 3, "Concurrent reply thread fetches in API mode")
	cmd.Flags().StringVar(&proxyURL, "proxy", "", "Optional HTTP/SOCKS5 proxy URL")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Emit JSON result to stdout")
	cmd.Flags().BoolVar(&anonymize, "anonymize", false, "Anonymize usernames and PII in exported campaign files")

	return cmd
}

func buildAnalyzeCmd() *cobra.Command {
	var (
		provider       string
		model          string
		baseURL        string
		apiKey         string
		acpAgent       string
		acpCmd         string
		brandHandle    string
		anonymize      bool
		maxSubstantive int
		outDir         string
		importSummary  string
		jsonOutput     bool
	)

	cmd := &cobra.Command{
		Use:   "analyze [export_file.xlsx|csv|json|jsonl]",
		Short: "Run AI sentiment & aspect-based comment insights (Installed ACP Agent, Ollama, Gemini, OpenAI, or Anthropic)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(importSummary) != "" {
				bundle, err := insights.ImportReportFromSummaryFile(importSummary)
				if err != nil {
					return err
				}
				if jsonOutput {
					return json.NewEncoder(os.Stdout).Encode(bundle)
				}
				fmt.Print(bundle.MarkdownReport)
				return nil
			}

			if len(args) != 1 {
				return errors.New("provide an exported comment file (.xlsx, .csv, .json, or .jsonl) or --import-summary")
			}

			comments, meta, err := insights.LoadCommentsFromFile(args[0])
			if err != nil {
				return err
			}
			if len(comments) == 0 {
				return errors.New("no comments found in input file")
			}

			cfgStore := insights.NewConfigStore("")
			saved := cfgStore.GetPublicConfig()
			effProvider := strings.TrimSpace(provider)
			if effProvider == "" {
				effProvider = saved.Provider
			}
			effModel := strings.TrimSpace(model)
			if effModel == "" && effProvider == saved.Provider {
				effModel = saved.Model
			}
			effBaseURL := strings.TrimSpace(baseURL)
			if effBaseURL == "" && effProvider == saved.Provider {
				effBaseURL = saved.BaseURL
			}
			effKey := cfgStore.ResolveAPIKey(effProvider, apiKey)
			effACPAgent := strings.TrimSpace(acpAgent)
			if effACPAgent == "" {
				effACPAgent = saved.ACPAgentID
			}
			effACPCmd := strings.TrimSpace(acpCmd)
			if effACPCmd == "" {
				effACPCmd = saved.ACPCommand
			}

			client, err := insights.NewProviderClient(insights.ProviderOptions{
				Provider:   effProvider,
				Model:      effModel,
				BaseURL:    effBaseURL,
				APIKey:     effKey,
				ACPAgentID: effACPAgent,
				ACPCommand: effACPCmd,
			})
			if err != nil {
				return err
			}

			bundle, err := insights.Run(cmd.Context(), client, insights.RunOptions{
				Comments:            comments,
				SourceMetadata:      meta,
				BrandHandle:         brandHandle,
				AnonymizeBeforeSend: anonymize,
				MaxSubstantive:      maxSubstantive,
				OnProgress: func(ev insights.ProgressEvent) {
					if !jsonOutput {
						fmt.Fprintf(os.Stderr, "[%s] %s\n", ev.Stage, ev.Message)
					}
				},
			})
			if err != nil {
				return err
			}

			written, err := insights.ExportBundle(bundle, comments, outDir)
			if err != nil {
				return err
			}

			if jsonOutput {
				return json.NewEncoder(os.Stdout).Encode(map[string]any{
					"type":   "insights_result",
					"bundle": bundle,
					"files":  written,
				})
			}

			fmt.Printf("Analysis complete (%s / %s)! Analyzed %d substantive comments.\n",
				bundle.Provider, bundle.Model, bundle.Summary.Dataset.AnalyzedCount)
			for _, p := range written {
				fmt.Printf("Saved: %s\n", p)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&provider, "provider", "", "AI provider: acp, ollama, gemini, openai, or anthropic (defaults to saved GUI config)")
	cmd.Flags().StringVar(&model, "model", "", "Model name (defaults to provider default)")
	cmd.Flags().StringVar(&baseURL, "base-url", "", "Optional custom API base URL")
	cmd.Flags().StringVar(&apiKey, "api-key", "", "Optional API key (or set GEMINI_API_KEY / OPENAI_API_KEY / ANTHROPIC_API_KEY)")
	cmd.Flags().StringVar(&acpAgent, "acp-agent", "auto", "Installed ACP agent ID when using --provider acp (auto, agy, opencode, kiro, gemini, claude-acp, codex-acp, goose)")
	cmd.Flags().StringVar(&acpCmd, "acp-cmd", "", "Optional custom ACP stdio command (e.g. 'my-agent --acp')")
	cmd.Flags().StringVar(&brandHandle, "brand-handle", "", "Optional brand @handle to detect unanswered questions")
	cmd.Flags().BoolVar(&anonymize, "anonymize", true, "Anonymize usernames before sending comments to cloud LLM")
	cmd.Flags().IntVar(&maxSubstantive, "max-substantive", 300, "Maximum substantive comments via stratified sampling (0 = all)")
	cmd.Flags().StringVarP(&outDir, "out-dir", "o", "output/insights", "Directory to save summary_stats.json, insights_report.md, and enriched_comments.xlsx")
	cmd.Flags().StringVar(&importSummary, "import-summary", "", "Render Markdown report offline from an existing summary_stats.json")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Emit JSON report bundle to stdout")

	return cmd
}

func buildAgentsCmd() *cobra.Command {
	var (
		verify     bool
		jsonOutput bool
	)
	cmd := &cobra.Command{
		Use:   "agents",
		Short: "Detect installed local ACP-compatible AI agents (zero API key required)",
		RunE: func(cmd *cobra.Command, args []string) error {
			agents := insights.DiscoverACPAgents()
			if verify {
				for i := range agents {
					if !agents[i].Installed {
						continue
					}
					if verified, _, err := insights.VerifyACPAgent(cmd.Context(), agents[i]); err == nil {
						agents[i] = verified
					}
				}
			}

			if jsonOutput {
				return json.NewEncoder(os.Stdout).Encode(agents)
			}

			found := 0
			for _, a := range agents {
				if a.Installed {
					found++
					extra := ""
					if a.AgentName != "" {
						extra = fmt.Sprintf("  [ACP verified: %s]", strings.TrimSpace(a.AgentName+" "+a.AgentVersion))
					}
					fmt.Printf("  [INSTALLED] %-12s %-20s %s%s\n", a.ID, a.Name, a.BinaryPath, extra)
				}
			}
			if found == 0 {
				fmt.Println("No ACP-compatible AI agents detected on this machine.")
				fmt.Println("Supported agents: Antigravity (agy), Claude Code ACP, Codex ACP, Gemini CLI, OpenCode, Kiro, Goose, Qwen Code, Cline.")
			} else {
				fmt.Printf("\nFound %d installed ACP agent(s). Run: discoursa analyze <export.xlsx> --provider acp\n", found)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&verify, "verify", false, "Verify each installed agent with a live ACP initialize handshake")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Emit detected agents as JSON")
	return cmd
}

func buildLoginCmd() *cobra.Command {
	var (
		sourceFlag  string
		sessionPath string
		timeoutSec  int
		fromBrowser bool
		browserName string
		fresh       bool
		manual      bool
		skipVerify  bool
	)

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Import or capture an Instagram or X session",
		RunE: func(cmd *cobra.Command, args []string) error {
			platform := engine.NormalizePlatform(sourceFlag)
			if platform == models.PlatformAuto {
				platform = models.PlatformInstagram
			}
			if platform == models.PlatformX {
				targetPath := sessionPath
				if targetPath == "" {
					targetPath = xsource.DefaultSessionPath()
				}
				var (
					sess session.Info
					err  error
				)
				switch {
				case fromBrowser:
					fmt.Println("Scanning installed browsers for an active X session...")
					var label string
					sess, label, err = xsource.ImportFromBrowsers(cmd.Context(), targetPath, browserName, nil)
					if err != nil {
						return err
					}
					fmt.Printf("Imported X cookies from %s.\n", label)
				case manual:
					reader := bufio.NewReader(os.Stdin)
					authToken, err := promptSecret(reader, "X auth_token (required): ")
					if err != nil {
						return err
					}
					ct0, err := promptSecret(reader, "X ct0 (required): ")
					if err != nil {
						return err
					}
					sess, err = xsource.SaveSession(targetPath, map[string]string{
						"auth_token": authToken,
						"ct0":        ct0,
					})
					if err != nil {
						return err
					}
				default:
					if fresh {
						if rerr := xsource.ResetBrowserProfile(); rerr != nil {
							return rerr
						}
						fmt.Println("Cleared persistent X browser profile for a fresh login.")
					}
					fmt.Println("Opening X in your browser (persistent profile)...")
					fmt.Println("Your password is never entered into or stored by discoursa.")
					sess, err = xsource.InteractiveLogin(cmd.Context(), engine.FindSystemBrowser(), targetPath, time.Duration(timeoutSec)*time.Second)
					if err != nil {
						return err
					}
				}
				if !skipVerify {
					ver := xsource.VerifySession(cmd.Context(), sess, nil)
					if ver.Valid {
						if sess.Path != "" && (ver.Username != "" || ver.UserID != "") {
							_ = xsource.SaveSessionMetadata(sess.Path, ver.Username, ver.UserID)
						}
						if ver.Username != "" {
							fmt.Printf("Signed in to X as @%s.\n", ver.Username)
						} else {
							fmt.Println("X session verified.")
						}
					} else {
						fmt.Fprintf(os.Stderr, "Warning: X session saved, but live verification reported: %s\n", ver.Message)
					}
				}
				fmt.Printf("X session saved locally (0600) to: %s\n", sess.Path)
				return nil
			}
			if platform != models.PlatformInstagram {
				return fmt.Errorf("unsupported platform %q (expected instagram or x)", sourceFlag)
			}

			targetPath := sessionPath
			if targetPath == "" {
				targetPath = session.DefaultPath()
			}

			var (
				sess session.Info
				err  error
			)

			switch {
			case fromBrowser:
				fmt.Println("Scanning installed browsers for an active Instagram session...")
				var label string
				sess, label, err = session.ImportFromBrowsers(cmd.Context(), targetPath, browserName, nil)
				if err != nil {
					return err
				}
				fmt.Printf("Imported cookies from %s.\n", label)
			case manual:
				sess, err = runManualLogin(cmd.Context(), targetPath)
				if err != nil {
					return err
				}
			default:
				if fresh {
					if rerr := engine.ResetBrowserProfile(); rerr != nil {
						return rerr
					}
					fmt.Println("Cleared persistent browser profile for a fresh login.")
				}
				fmt.Println("Opening Instagram in your browser (persistent profile)...")
				fmt.Println("Your password is never entered into or stored by discoursa.")
				fmt.Printf("If already signed in, your session will be captured automatically. Waiting up to %ds...\n", timeoutSec)
				sess, err = engine.InteractiveLogin(cmd.Context(), targetPath, time.Duration(timeoutSec)*time.Second)
				if err != nil {
					return err
				}
			}

			if !skipVerify {
				ver := session.Verify(cmd.Context(), sess, nil)
				if ver.Valid {
					if ver.Username != "" {
						fmt.Printf("Signed in as @%s.\n", ver.Username)
					} else {
						fmt.Println("Session verified.")
					}
				} else {
					fmt.Fprintf(os.Stderr, "Warning: session saved, but live verification reported: %s\n", ver.Message)
				}
			}

			fmt.Printf("Session saved locally (0600) to: %s\n", sess.Path)
			return nil
		},
	}

	cmd.Flags().StringVar(&sourceFlag, "platform", "instagram", "Platform session to manage: instagram or x")
	cmd.Flags().StringVar(&sessionPath, "session", "", "Path to save session JSON file (defaults to OS config dir)")
	cmd.Flags().IntVar(&timeoutSec, "timeout", 300, "Max seconds to wait for browser login")
	cmd.Flags().BoolVar(&fromBrowser, "from-browser", false, "Import existing Instagram cookies directly from an installed browser (fastest)")
	cmd.Flags().StringVar(&browserName, "browser", "", "Optional browser filter for --from-browser (e.g. chrome, brave, edge, firefox, safari)")
	cmd.Flags().BoolVar(&fresh, "fresh", false, "Reset the persistent browser login profile before opening Instagram")
	cmd.Flags().BoolVar(&manual, "manual", false, "Enter IG_SESSION_ID (and optional IG_CSRF_TOKEN) manually instead of opening a browser")
	cmd.Flags().BoolVar(&skipVerify, "no-verify", false, "Skip live verification check after saving session")

	return cmd
}

func runManualLogin(ctx context.Context, targetPath string) (session.Info, error) {
	reader := bufio.NewReader(os.Stdin)

	sessionID, err := promptSecret(reader, "Instagram sessionid (required): ")
	if err != nil {
		return session.Info{}, err
	}
	if sessionID == "" {
		return session.Info{}, errors.New("sessionid cannot be empty")
	}

	csrfToken, err := promptSecret(reader, "Instagram csrftoken (optional, press Enter to auto-fetch): ")
	if err != nil {
		return session.Info{}, err
	}

	if csrfToken == "" {
		fmt.Println("Fetching csrftoken from instagram.com...")
		if fetched, ferr := session.FetchCSRFToken(ctx, nil, sessionID); ferr == nil && fetched != "" {
			csrfToken = fetched
		}
	}

	cookies := map[string]string{
		"sessionid": sessionID,
	}
	if csrfToken != "" {
		cookies["csrftoken"] = csrfToken
	}

	return session.Save(targetPath, cookies)
}

func promptSecret(reader *bufio.Reader, prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(b)), nil
	}
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func buildStatusCmd() *cobra.Command {
	var (
		sourceFlag  string
		sessionPath string
		verify      bool
	)

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Inspect saved Instagram or X session status",
		RunE: func(cmd *cobra.Command, args []string) error {
			platform := engine.NormalizePlatform(sourceFlag)
			if platform == models.PlatformAuto {
				platform = models.PlatformInstagram
			}
			if platform == models.PlatformX {
				sess := xsource.LoadSession(sessionPath)
				fmt.Printf("Source (X):    %s\n", sess.Source)
				fmt.Printf("Authenticated: %v\n", xsource.IsAuthenticated(sess))
				fmt.Printf("auth_token:    %v\n", strings.TrimSpace(sess.Cookies["auth_token"]) != "")
				fmt.Printf("ct0:           %v\n", strings.TrimSpace(sess.Cookies["ct0"]) != "")
				if sess.Username != "" {
					fmt.Printf("Username:      @%s\n", sess.Username)
				}
				if browser := engine.FindSystemBrowser(); browser != "" {
					fmt.Printf("Browser (CDP): %s\n", browser)
				} else {
					fmt.Println("Browser (CDP): not found (API engine + manual login still work)")
				}
				if xsource.HasBrowserProfile() {
					fmt.Printf("Login Profile: persistent (%s)\n", xsource.DefaultBrowserProfileDir())
				} else {
					fmt.Println("Login Profile: not initialized")
				}
				if verify && xsource.IsAuthenticated(sess) {
					res := xsource.VerifySession(cmd.Context(), sess, nil)
					if res.Valid {
						if res.Username != "" {
							fmt.Printf("Live Check:    OK (@%s)\n", res.Username)
						} else {
							fmt.Println("Live Check:    OK")
						}
					} else {
						fmt.Printf("Live Check:    FAILED (%s)\n", res.Message)
					}
				}
				return nil
			}

			sess := session.Load(sessionPath)
			fmt.Printf("Authenticated: %v\n", sess.IsAuthenticated())
			fmt.Printf("Source:        %s\n", sess.Source)
			fmt.Printf("CSRF Token:    %v\n", sess.CSRFToken() != "")
			if sess.UserID() != "" {
				fmt.Printf("User ID:       %s\n", sess.UserID())
			}
			if browser := engine.FindSystemBrowser(); browser != "" {
				fmt.Printf("Browser (CDP): %s\n", browser)
			} else {
				fmt.Println("Browser (CDP): not found (API engine + manual login still work)")
			}
			if engine.HasBrowserProfile() {
				fmt.Printf("Login Profile: persistent (%s)\n", engine.DefaultBrowserProfileDir())
			} else {
				fmt.Println("Login Profile: not initialized")
			}

			if verify && sess.IsAuthenticated() {
				res := session.Verify(cmd.Context(), sess, nil)
				if res.Valid {
					if res.Username != "" {
						fmt.Printf("Live Check:    OK (@%s)\n", res.Username)
					} else {
						fmt.Println("Live Check:    OK")
					}
				} else {
					fmt.Printf("Live Check:    FAILED (%s)\n", res.Message)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&sourceFlag, "platform", "instagram", "Platform session to inspect: instagram or x")
	cmd.Flags().StringVar(&sessionPath, "session", "", "Path to saved session JSON file")
	cmd.Flags().BoolVar(&verify, "verify", false, "Verify session live against Instagram")

	return cmd
}

func buildLogoutCmd() *cobra.Command {
	var (
		sourceFlag   string
		sessionPath  string
		resetBrowser bool
	)

	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Delete the locally saved Instagram or X session (and optionally reset the persistent browser profile)",
		RunE: func(cmd *cobra.Command, args []string) error {
			platform := engine.NormalizePlatform(sourceFlag)
			if platform == models.PlatformAuto {
				platform = models.PlatformInstagram
			}
			if platform == models.PlatformX {
				target := sessionPath
				if target == "" {
					target = xsource.DefaultSessionPath()
				}
				if err := xsource.ClearSession(target); err != nil {
					return err
				}
				fmt.Printf("Cleared saved X session at: %s\n", target)
				if resetBrowser {
					if err := xsource.ResetBrowserProfile(); err != nil {
						return err
					}
					fmt.Printf("Reset persistent X browser profile at: %s\n", xsource.DefaultBrowserProfileDir())
				}
				return nil
			}

			target := sessionPath
			if target == "" {
				target = session.DefaultPath()
			}
			if err := session.Clear(target); err != nil {
				return err
			}
			fmt.Printf("Cleared saved session at: %s\n", target)

			if resetBrowser {
				if err := engine.ResetBrowserProfile(); err != nil {
					return err
				}
				fmt.Printf("Reset persistent browser profile at: %s\n", engine.DefaultBrowserProfileDir())
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&sourceFlag, "platform", "instagram", "Platform session to clear: instagram or x")
	cmd.Flags().StringVar(&sessionPath, "session", "", "Path to saved session JSON file")
	cmd.Flags().BoolVar(&resetBrowser, "reset-browser", false, "Also wipe the persistent browser login profile (useful if Instagram refuses the session)")
	return cmd
}

func buildVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print discoursa version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("discoursa %s (commit: %s, built: %s)\n", version, commit, date)
		},
	}
}

func buildMonitorCmd() *cobra.Command {
	monCmd := &cobra.Command{
		Use:   "monitor",
		Short: "Manage and execute scheduled local social listening watch rules",
	}

	var (
		dbPath      string
		sessionPath string
		maxJobs     int
		jsonOutput  bool
	)
	runDueCmd := &cobra.Command{
		Use:   "run-due",
		Short: "Claim and execute all currently due watch rules once (headless background worker)",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			runner := &monitor.Runner{
				Store:       st,
				AIConfig:    insights.NewConfigStore(""),
				DefaultSess: sessionPath,
			}
			results, err := runner.RunDue(cmd.Context(), maxJobs)
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(os.Stdout).Encode(results)
			}
			if len(results) == 0 {
				fmt.Println("No due watch rules at this time.")
				return nil
			}
			for _, r := range results {
				status := "unknown"
				newCnt := 0
				if r.Run != nil {
					status = r.Run.Status
					newCnt = r.Run.NewCommentCount
				}
				fmt.Printf("Watch %s: status=%s new_comments=%d alerts=%d\n", r.WatchID, status, newCnt, len(r.AlertsRaised))
			}
			return nil
		},
	}
	runDueCmd.Flags().StringVar(&dbPath, "db", "", "Path to toolkit SQLite database (defaults to OS config dir)")
	runDueCmd.Flags().StringVar(&sessionPath, "session", "", "Default Instagram session JSON path")
	runDueCmd.Flags().IntVar(&maxJobs, "max-jobs", 10, "Maximum due watches to process in one invocation")
	runDueCmd.Flags().BoolVar(&jsonOutput, "json", false, "Emit run summaries as JSON")

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show OS background scheduler status and active watch rules",
		RunE: func(cmd *cobra.Command, args []string) error {
			sched := monitor.GetSchedulerStatus()
			fmt.Printf("Platform:   %s (supported=%v)\n", sched.Platform, sched.Supported)
			fmt.Printf("Registered: %v\n", sched.Registered)
			fmt.Printf("Helper:     %s\n", sched.HelperPath)
			if sched.RegistrationPath != "" {
				fmt.Printf("Target:     %s\n", sched.RegistrationPath)
			}
			fmt.Printf("Note:       %s\n", sched.Note)
			return nil
		},
	}

	var intervalMin int
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Register the OS user background scheduler trigger (macOS LaunchAgent / Windows Task Scheduler)",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := monitor.RegisterOSScheduler("", intervalMin)
			if err != nil {
				return err
			}
			fmt.Printf("Registered background monitor (%s) every %d minutes.\n", st.RegistrationPath, intervalMin)
			return nil
		},
	}
	installCmd.Flags().IntVar(&intervalMin, "interval", 15, "Scheduler polling interval in minutes")

	uninstallCmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Unregister and disable the OS user background scheduler trigger",
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := monitor.UnregisterOSScheduler(); err != nil {
				return err
			}
			fmt.Println("Unregistered background monitor.")
			return nil
		},
	}

	monCmd.AddCommand(runDueCmd, statusCmd, installCmd, uninstallCmd)
	return monCmd
}
