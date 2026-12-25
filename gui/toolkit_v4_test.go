package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/inbox"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestToolkitV36ToV40EndToEndInApp(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "suite_v4.db")
	app.aiConfigStore = insights.NewFileOnlyConfigStore(tmp)
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	// 0. Custom Indonesian Brand Terminology
	if _, err := app.SaveBrandTerminology(store.BrandTerminology{
		Term:             "brandx",
		CanonicalMeaning: "Brand X",
		Kind:             "competitor_alias",
	}); err != nil {
		t.Fatalf("SaveBrandTerminology failed: %v", err)
	}
	if _, err := app.SaveBrandTerminology(store.BrandTerminology{
		Term:             "glowdrop",
		CanonicalMeaning: "Glow Drop Serum 30ml",
		Kind:             "product_nickname",
	}); err != nil {
		t.Fatalf("SaveBrandTerminology 2 failed: %v", err)
	}

	// 1. Cross-platform data imports (Instagram + TikTok)
	igCSV := filepath.Join(tmp, "ig_campaign.csv")
	_ = os.WriteFile(igCSV, []byte("id,user_id,username,text,like_count,post_shortcode,created_at\n"+
		"ig1,1,siti_id,\"Ongkir ke Surabaya mahal banget kak, ada gratis ongkir di Shopee?\",12,POSTA,2026-12-10T10:00:00Z\n"+
		"ig2,2,dina_id,Tolong bikin travel size atau ukuran kecil dong buat glowdrop!,20,POSTA,2026-12-11T10:00:00Z\n"+
		"ig3,3,budi_id,Aku pindah dari brandx gara-gara pengiriman mereka lama banget,8,POSTA,2026-12-12T10:00:00Z\n"+
		"ig4,4,sarc_id,bagus banget ya baru dipakai sehari udah rusak 😂,15,POSTA,2026-12-13T10:00:00Z\n"+
		"ig5,5,fan_id,Suka banget glowdrop bikin glowing parah dan worth it!,18,POSTA,2026-12-14T10:00:00Z\n"), 0o600)

	ttCSV := filepath.Join(tmp, "tiktok_campaign.csv")
	_ = os.WriteFile(ttCSV, []byte("cid,unique_id,text,digg_count,aweme_id,create_time\n"+
		"tt1,maya_tt,Spill link keranjang kuning dong! Bebas kilap beneran nampol?,14,POSTB,2026-12-15T10:00:00Z\n"+
		"tt2,rani_tt,Kapan restock ukuran kecil kak? Mau auto co bebas kilap!,11,POSTB,2026-12-16T10:00:00Z\n"), 0o600)

	impIG, err := app.CommitCommentImport(igCSV, importer.CommentImportOptions{Label: "IG KOL Nadia", CreatorLabel: "@nadia"})
	if err != nil || impIG.Snapshot == nil {
		t.Fatalf("IG import failed: %v", err)
	}
	impTT, err := app.CommitCommentImport(ttCSV, importer.CommentImportOptions{Label: "TikTok Creator Maya", CreatorLabel: "@maya", SourcePlatform: "auto"})
	if err != nil || impTT.Preview.DetectedPlatform != "tiktok" {
		t.Fatalf("TikTok import failed: %+v err=%v", impTT.Preview, err)
	}

	// 2. v3.6 Community Inbox + Morning Summary + AI Reply Assistant + Human Approval Gate + Templates
	syncRes, err := app.SyncCommunityInbox(nil, "@glowbrand")
	if err != nil || syncRes.SyncedCount < 5 {
		t.Fatalf("SyncCommunityInbox failed: %+v err=%v", syncRes, err)
	}
	tpls, err := app.ListReplyTemplates("all")
	if err != nil || len(tpls) < 4 {
		t.Fatalf("expected seeded starter reply templates, got %d err=%v", len(tpls), err)
	}
	items, err := app.ListCommunityInbox("open", "all")
	if err != nil || len(items) == 0 {
		t.Fatalf("ListCommunityInbox failed: %+v err=%v", items, err)
	}
	sug, err := app.GenerateInboxReplySuggestion(GenerateInboxReplyInput{InboxItemID: items[0].ID, UseAI: false})
	if err != nil || !sug.RequiresApproval || sug.PrimaryReply == "" {
		t.Fatalf("GenerateInboxReplySuggestion failed: %+v err=%v", sug, err)
	}
	approve := true
	updatedInb, err := app.UpdateInboxItemWorkflow(inbox.WorkflowUpdate{
		ID:            items[0].ID,
		Assignee:      "Ayu",
		InternalNotes: "Escalated to ops",
		DraftReply:    sug.PrimaryReply,
		ApproveReply:  &approve,
		ApprovedBy:    "Marketing Lead",
		MarkResponded: true,
	})
	if err != nil || !updatedInb.ReplyApproved || updatedInb.Status != "resolved" {
		t.Fatalf("UpdateInboxItemWorkflow failed: %+v err=%v", updatedInb, err)
	}

	// 3. v3.7 Marketing Intelligence (7 tools) + Trend Radar + Personas + Daily Brief
	mi, err := app.RunMarketingIntelligence(MarketingIntelligenceRequest{TargetMessages: []string{"bebas kilap"}})
	if err != nil || len(mi.PurchaseBarriers) == 0 || len(mi.UnmetDemand) == 0 || len(mi.CompetitorSwitching) == 0 || mi.MessageRecall.MatchedComments == 0 {
		t.Fatalf("RunMarketingIntelligence incomplete: %+v err=%v", mi, err)
	}
	trends, err := app.RunTrendRadar(nil)
	if err != nil || trends.SampleSize == 0 {
		t.Fatalf("RunTrendRadar failed: %+v err=%v", trends, err)
	}
	personas, err := app.BuildAudiencePersonas(nil)
	if err != nil || len(personas) == 0 {
		t.Fatalf("BuildAudiencePersonas failed: %+v err=%v", personas, err)
	}
	brief, err := app.GenerateDailyMarketingBrief(nil)
	if err != nil || brief.Markdown == "" {
		t.Fatalf("GenerateDailyMarketingBrief failed: %+v err=%v", brief, err)
	}
	if len(app.ListIndonesianSlangDictionary()) < 20 || len(app.ListIndonesianCampaignCalendar()) == 0 {
		t.Fatal("expected Indonesian slang dictionary and campaign calendar")
	}

	// 4. v3.8 Content Gap + Repurposing (4 formats) + Creative Lab + Editorial Calendar + UGC
	gaps, err := app.AnalyzeContentGaps(nil)
	if err != nil || len(gaps) == 0 {
		t.Fatalf("AnalyzeContentGaps failed: %+v err=%v", gaps, err)
	}
	repurposed, err := app.RepurposeContentInsight(GenerateDraftInput{TopicTitle: gaps[0].Topic, UseAI: false})
	if err != nil || len(repurposed.Artifacts) != 4 {
		t.Fatalf("RepurposeContentInsight failed: %+v err=%v", repurposed, err)
	}
	lab, err := app.RunCreativePerformanceLab(nil, "")
	if err != nil || lab.AnalyzedPosts < 2 {
		t.Fatalf("RunCreativePerformanceLab failed: %+v err=%v", lab, err)
	}
	calItems, err := app.AutoPopulateEditorialCalendar(nil)
	if err != nil || len(calItems) == 0 {
		t.Fatalf("AutoPopulateEditorialCalendar failed: %+v err=%v", calItems, err)
	}
	ugcItems, err := app.DiscoverUGCFromSnapshots(nil)
	if err != nil || len(ugcItems) == 0 {
		t.Fatalf("DiscoverUGCFromSnapshots failed: %+v err=%v", ugcItems, err)
	}

	// 5. v3.9 KOL Intelligence + Shortlist + Budget Simulator + A/B Experiment Tracker
	if _, err := app.SaveKOLShortlistItem(store.KOLShortlistItem{
		CreatorHandle: "nadia", DisplayLabel: "@nadia", Tier: "micro", EstimatedFee: 3000000, Currency: "IDR",
		DisclosureAdTag: true, DisclosureBriefApproved: true,
	}); err != nil {
		t.Fatalf("SaveKOLShortlistItem failed: %v", err)
	}
	kols, err := app.EvaluateKOLIntelligence(KOLIntelligenceRequest{TargetMessages: []string{"bebas kilap"}})
	if err != nil || len(kols) == 0 {
		t.Fatalf("EvaluateKOLIntelligence failed: %+v err=%v", kols, err)
	}
	sim, err := app.SimulateKOLBudgetAllocation(BudgetSimulationRequest{TotalBudget: 25000000, Currency: "IDR"})
	if err != nil || len(sim.Allocations) == 0 {
		t.Fatalf("SimulateKOLBudgetAllocation failed: %+v err=%v", sim, err)
	}
	exp, err := app.SaveCampaignExperiment(store.CampaignExperiment{
		Title: "IG vs TikTok CTA", VariantALabel: "IG Post", VariantBLabel: "TikTok Video",
		VariantAShortcodes: []string{"POSTA"}, VariantBShortcodes: []string{"POSTB"},
		PrimaryMetric: "intent_rate", Status: "running",
	})
	if err != nil {
		t.Fatalf("SaveCampaignExperiment failed: %v", err)
	}
	ev, err := app.EvaluateCampaignExperiment(exp.ID)
	if err != nil || ev.Summary == "" {
		t.Fatalf("EvaluateCampaignExperiment failed: %+v err=%v", ev, err)
	}

	// 6. v4.0 Unified Marketing Command Dashboard
	dash, err := app.GetCommandDashboard()
	if err != nil || len(dash.Platforms) < 2 || dash.TotalComments != 7 || dash.Pipeline.CalendarTotal == 0 {
		t.Fatalf("GetCommandDashboard failed: %+v err=%v", dash, err)
	}
}

func TestToolkitInboxPreviewAndUndoBatch(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "inbox_preview.db")
	app.aiConfigStore = insights.NewFileOnlyConfigStore(tmp)
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	csvPath := filepath.Join(tmp, "ig_comments.csv")
	_ = os.WriteFile(csvPath, []byte("id,user_id,username,text,like_count,post_shortcode,created_at\n"+
		"c1,1,buyer_1,Spill link keranjang kuning dong kak mau checkout!,3,POSTA,2026-12-10T10:00:00Z\n"+
		"c2,2,q1,Apakah serum ini aman untuk kulit sensitif?,1,POSTA,2026-12-11T10:00:00Z\n"+
		"c3,3,noise1,,0,POSTA,2026-12-11T10:00:00Z\n"+
		"c4,4,noise2,DM it on @promo_page,0,POSTA,2026-12-11T10:00:00Z\n"), 0o600)
	imp, err := app.CommitCommentImport(csvPath, importer.CommentImportOptions{Label: "IG Scope", CreatorLabel: "@nadia"})
	if err != nil || imp.Snapshot == nil {
		t.Fatalf("import failed: %v", err)
	}

	// Preview: workspace-wide (no explicit snapshot IDs) must warn, and must not write DB.
	prev, err := app.PreviewCommunityInbox(nil, "@glowbrand")
	if err != nil {
		t.Fatalf("PreviewCommunityInbox failed: %v", err)
	}
	// Importer drops the empty-text row; 3 comments survive: 2 candidates + 1 spam noise.
	if prev.TotalComments != 3 || prev.CandidateConversations != 2 || prev.NewCount != 2 || prev.ExistingCount != 0 {
		t.Fatalf("unexpected preview: %+v", prev)
	}
	if prev.SkippedNoise != 1 || prev.SkippedReasons["spam"] != 1 {
		t.Fatalf("unexpected preview noise breakdown: %+v", prev)
	}
	if prev.ScopeWarning == "" || prev.Scope == nil || prev.SourceNote == "" {
		t.Fatalf("expected scope warning and source note: %+v", prev)
	}
	if items, _ := app.ListCommunityInbox("all", "all"); len(items) != 0 {
		t.Fatalf("preview must not write inbox items, got %d", len(items))
	}

	// Selected snapshot scope warning differs from workspace-wide.
	prevSel, err := app.PreviewCommunityInbox([]string{imp.Snapshot.ID}, "@glowbrand")
	if err != nil || prevSel.Scope == nil || !prevSel.Scope.Explicit {
		t.Fatalf("selected preview failed: %+v err=%v", prevSel, err)
	}
	if prevSel.ScopeWarning == "" || prevSel.ScopeWarning == prev.ScopeWarning {
		t.Fatalf("expected distinct selected-dataset scope warning, got %q vs %q", prevSel.ScopeWarning, prev.ScopeWarning)
	}

	// Confirm sync creates a batch; undo removes created items cleanly.
	res, err := app.SyncCommunityInbox([]string{imp.Snapshot.ID}, "@glowbrand")
	if err != nil || res.BatchID == "" || res.NewCount != 2 {
		t.Fatalf("SyncCommunityInbox failed: %+v err=%v", res, err)
	}
	last, err := app.GetLastInboxImport()
	if err != nil || last == nil || last.ID != res.BatchID || len(last.CreatedItemIDs) != 2 {
		t.Fatalf("GetLastInboxImport mismatch: %+v err=%v", last, err)
	}
	undo, err := app.UndoLastInboxImport()
	if err != nil || undo.RemovedCount != 2 || undo.KeptUpdatedCount != 0 {
		t.Fatalf("UndoLastInboxImport failed: %+v err=%v", undo, err)
	}
	if items, _ := app.ListCommunityInbox("all", "all"); len(items) != 0 {
		t.Fatalf("expected all created items removed, got %d", len(items))
	}
	if last, _ := app.GetLastInboxImport(); last == nil || last.UndoneAt == "" {
		t.Fatalf("expected last import marked undone, got %+v", last)
	}
	if _, err := app.UndoLastInboxImport(); err == nil {
		t.Fatal("expected second undo to error")
	}
}
