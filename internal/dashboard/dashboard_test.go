package dashboard

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/inbox"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestCrossPlatformImportAndCommandDashboard(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(filepath.Join(tmp, "dash.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	// Cross-platform TikTok CSV import
	ttPath := filepath.Join(tmp, "tiktok_comments.csv")
	_ = os.WriteFile(ttPath, []byte("cid,unique_id,text,digg_count,aweme_id\n"+
		"t1,rina_tt,Spill link keranjang kuning dong! Ongkir mahal gak?,12,730001\n"+
		"t2,budi_tt,Bikin ukuran travel size dong kak!,9,730001\n"), 0o600)

	resTT, err := importer.CommitCommentImport(st, ttPath, importer.CommentImportOptions{
		WorkspaceID:    "default",
		Label:          "TikTok Viral Reel",
		SourcePlatform: "auto",
	})
	if err != nil || resTT.Preview.DetectedPlatform != "tiktok" {
		t.Fatalf("expected auto-detected tiktok import, got %+v err=%v", resTT.Preview, err)
	}

	// Cross-platform Shopee reviews CSV import
	shPath := filepath.Join(tmp, "shopee_reviews.csv")
	_ = os.WriteFile(shPath, []byte("order_sn,buyer_username,ulasan,product_name\n"+
		"s1,siti_shop,Bagus banget worth it dan pengiriman cepat!,GlowSerum\n"+
		"s2,dina_shop,bagus banget ya baru dipakai sehari udah rusak 😂,GlowSerum\n"), 0o600)

	resSH, err := importer.CommitCommentImport(st, shPath, importer.CommentImportOptions{
		WorkspaceID:    "default",
		Label:          "Shopee Product Reviews",
		SourcePlatform: "shopee",
	})
	if err != nil || resSH.Preview.DetectedPlatform != "shopee" {
		t.Fatalf("expected shopee import, got %+v err=%v", resSH.Preview, err)
	}

	comments, _, _ := st.LoadDeduplicatedComments("default", []string{resTT.Snapshot.ID, resSH.Snapshot.ID})
	_, _ = inbox.SyncFromComments(st, "default", comments, "@ourbrand", nil, time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC))

	dash, err := BuildCommandDashboard(st, "default", time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("BuildCommandDashboard failed: %v", err)
	}
	if len(dash.Platforms) != 2 || dash.TotalComments != 4 {
		t.Fatalf("expected 2 platforms and 4 comments, got %+v", dash.Platforms)
	}
	if dash.DailyBrief.Markdown == "" || len(dash.UpcomingIDEvents) == 0 {
		t.Fatalf("expected daily brief and upcoming ID events in dashboard")
	}
}
