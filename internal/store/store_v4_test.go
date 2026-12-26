package store

import (
	"path/filepath"
	"testing"
)

func TestSchemaV2EntitiesRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "v4.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	// Inbox item
	inb, err := st.UpsertInboxItem(InboxItem{
		CommentID:     "c-100",
		Username:      "siti_buyer",
		CommentText:   "Spill link keranjang kuning dong kak!",
		Category:      "buying_intent",
		PriorityScore: 85,
		Severity:      "high",
	})
	if err != nil || inb.ID == "" {
		t.Fatalf("UpsertInboxItem failed: %v", err)
	}
	listInb, err := st.ListInboxItems("default", "open", "buying_intent")
	if err != nil || len(listInb) != 1 {
		t.Fatalf("ListInboxItems failed: %+v err=%v", listInb, err)
	}

	// Reply template
	tpl, err := st.SaveReplyTemplate(ReplyTemplate{
		Title:    "Shopee Link Reply",
		Category: "buying_intent",
		Language: "id",
		Body:     "Halo kak! Produk ready di Shopee official kami ya.",
		Shortcut: "/shopee",
	})
	if err != nil || tpl.ID == "" {
		t.Fatalf("SaveReplyTemplate failed: %v", err)
	}
	if err := st.IncrementReplyTemplateUsage("default", tpl.ID); err != nil {
		t.Fatalf("IncrementReplyTemplateUsage failed: %v", err)
	}
	tpls, _ := st.ListReplyTemplates("default", "buying_intent")
	if len(tpls) != 1 || tpls[0].UsageCount != 1 {
		t.Fatalf("unexpected reply templates: %+v", tpls)
	}

	// Editorial calendar
	cal, err := st.SaveEditorialCalendarItem(EditorialCalendarItem{
		Title:         "Ramadan Serum Q&A Reel",
		Format:        "reel",
		Pillar:        "Education",
		ScheduledDate: "2026-03-05",
		ApprovalStage: "drafting",
	})
	if err != nil || cal.ID == "" {
		t.Fatalf("SaveEditorialCalendarItem failed: %v", err)
	}

	// Experiment
	exp, err := st.SaveExperiment(CampaignExperiment{
		Title:              "Hook Question vs Bold Claim",
		Hypothesis:         "Question hook increases buying intent by 20%",
		VariantAShortcodes: []string{"POSTA"},
		VariantBShortcodes: []string{"POSTB"},
		Status:             "running",
	})
	if err != nil || exp.ID == "" {
		t.Fatalf("SaveExperiment failed: %v", err)
	}

	// UGC Asset
	ugc, err := st.SaveUGCAsset(UGCAsset{
		CreatorHandle:    "@fan_rara",
		QuoteText:        "Dipakai 2 minggu langsung glowing parah!",
		PermissionStatus: "requested",
		UsageRights:      "paid_ads",
	})
	if err != nil || ugc.ID == "" {
		t.Fatalf("SaveUGCAsset failed: %v", err)
	}

	// KOL Shortlist
	kol, err := st.SaveKOLShortlistItem(KOLShortlistItem{
		CreatorHandle:           "@nadia_beauty",
		DisplayLabel:            "Nadia Beauty",
		Tier:                    "micro",
		EstimatedFee:            5000000,
		Currency:                "IDR",
		DisclosureAdTag:         true,
		DisclosureBriefApproved: true,
		RenewalDecision:         "renew",
	})
	if err != nil || kol.ID == "" {
		t.Fatalf("SaveKOLShortlistItem failed: %v", err)
	}

	// Brand terminology
	term, err := st.SaveBrandTerminology(BrandTerminology{
		Term:             "glowdrop",
		CanonicalMeaning: "Glow Drop Vitamin C Serum",
		Kind:             "product_nickname",
	})
	if err != nil || term.ID == "" {
		t.Fatalf("SaveBrandTerminology failed: %v", err)
	}

	// Daily brief
	brf, err := st.SaveDailyBrief(DailyBriefRecord{
		BriefDate:   "2026-12-21",
		Title:       "Morning Marketing Brief",
		PayloadJSON: `{"ok":true}`,
	})
	if err != nil || brf.ID == "" {
		t.Fatalf("SaveDailyBrief failed: %v", err)
	}
}

func TestSchemaV4InboxImportBatches(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "v4-migrate.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	var version int
	if err := st.DB().QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if version < 4 {
		t.Fatalf("expected schema version >= 4, got %d", version)
	}

	it, err := st.UpsertInboxItem(InboxItem{CommentID: "c-v4", CommentText: "aman kak?", ImportBatchID: "inbbatch_x"})
	if err != nil || it.ImportBatchID != "inbbatch_x" {
		t.Fatalf("import_batch_id not persisted: %+v err=%v", it, err)
	}

	b, err := st.SaveInboxImportBatch(InboxImportBatch{
		WorkspaceID:    "default",
		SnapshotIDs:    []string{"s1"},
		ScopeSummary:   "Selected scope",
		CreatedItemIDs: []string{it.ID},
		UpdatedItemIDs: []string{"inb_other"},
		CreatedAt:      "2026-12-21T10:00:00Z",
	})
	if err != nil || b.ID == "" {
		t.Fatalf("SaveInboxImportBatch failed: %+v err=%v", b, err)
	}
	got, err := st.GetLatestInboxImportBatch("default")
	if err != nil || got == nil || got.ID != b.ID || len(got.CreatedItemIDs) != 1 || got.SnapshotIDs[0] != "s1" {
		t.Fatalf("GetLatestInboxImportBatch mismatch: %+v err=%v", got, err)
	}
	if err := st.MarkInboxImportBatchUndone("default", b.ID, "2026-12-21T11:00:00Z"); err != nil {
		t.Fatalf("MarkInboxImportBatchUndone failed: %v", err)
	}
	if undone, err := st.GetLatestInboxImportBatch("default"); err != nil || undone == nil || undone.UndoneAt == "" {
		t.Fatalf("expected latest batch marked undone, got %+v err=%v", undone, err)
	}
}
