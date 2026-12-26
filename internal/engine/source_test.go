package engine

import (
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestNormalizePlatform(t *testing.T) {
	cases := []struct {
		in   string
		want models.Platform
	}{
		{"", models.PlatformAuto},
		{"auto", models.PlatformAuto},
		{"AUTO", models.PlatformAuto},
		{"instagram", models.PlatformInstagram},
		{"ig", models.PlatformInstagram},
		{"insta", models.PlatformInstagram},
		{"youtube", models.PlatformYouTube},
		{"yt", models.PlatformYouTube},
		{"x", models.PlatformX},
		{"twitter", models.PlatformX},
		{"X.COM", models.PlatformX},
		{"twitter.com", models.PlatformX},
		{"tiktok", models.Platform("tiktok")},
		{"threads", models.PlatformThreads},
		{"threads.net", models.PlatformThreads},
		{"threads.com", models.PlatformThreads},
	}
	for _, tc := range cases {
		if got := NormalizePlatform(tc.in); got != tc.want {
			t.Errorf("NormalizePlatform(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveSourceAndParseTarget(t *testing.T) {
	tests := []struct {
		name         string
		platform     models.Platform
		rawURL       string
		wantPlatform models.Platform
		wantTargetID string
		wantErr      bool
	}{
		{
			name:         "auto detects instagram url",
			rawURL:       "https://www.instagram.com/p/C_abc12345/",
			wantPlatform: models.PlatformInstagram,
			wantTargetID: "C_abc12345",
		},
		{
			name:         "auto detects youtube url",
			rawURL:       "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
			wantPlatform: models.PlatformYouTube,
			wantTargetID: "dQw4w9WgXcQ",
		},
		{
			name:         "auto detects x.com url",
			rawURL:       "https://x.com/golang/status/1845678901234567890",
			wantPlatform: models.PlatformX,
			wantTargetID: "1845678901234567890",
		},
		{
			name:         "auto detects twitter.com url",
			rawURL:       "https://twitter.com/golang/status/1845678901234567890?s=20",
			wantPlatform: models.PlatformX,
			wantTargetID: "1845678901234567890",
		},
		{
			name:         "bare shortcode defaults to instagram",
			rawURL:       "C_abc12345",
			wantPlatform: models.PlatformInstagram,
			wantTargetID: "C_abc12345",
		},
		{
			name:         "explicit twitter alias resolves to x",
			platform:     models.Platform("twitter"),
			rawURL:       "1845678901234567890",
			wantPlatform: models.PlatformX,
			wantTargetID: "1845678901234567890",
		},
		{
			name:         "auto detects threads.net url",
			rawURL:       "https://www.threads.net/@meta/post/C8AbCdEf123",
			wantPlatform: models.PlatformThreads,
			wantTargetID: "C8AbCdEf123",
		},
		{
			name:         "auto detects threads.com url",
			rawURL:       "https://threads.com/@zuck/post/C9XyZ12345/",
			wantPlatform: models.PlatformThreads,
			wantTargetID: "C9XyZ12345",
		},
		{
			name:         "explicit threads platform accepts bare code",
			platform:     models.PlatformThreads,
			rawURL:       "C8AbCdEf123",
			wantPlatform: models.PlatformThreads,
			wantTargetID: "C8AbCdEf123",
		},
		{
			name:         "legacy twitter statuses path resolves to x",
			rawURL:       "https://twitter.com/golang/statuses/1845678901234567890",
			wantPlatform: models.PlatformX,
			wantTargetID: "1845678901234567890",
		},
		{
			name:     "unsupported explicit platform returns error",
			platform: models.Platform("myspace"),
			rawURL:   "https://myspace.com/post/1",
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			target, err := ParseTarget(tc.rawURL, tc.platform)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got target %+v", target)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if target.Platform != tc.wantPlatform {
				t.Fatalf("target.Platform = %q, want %q", target.Platform, tc.wantPlatform)
			}
			if target.ID != tc.wantTargetID {
				t.Fatalf("target.ID = %q, want %q", target.ID, tc.wantTargetID)
			}
		})
	}
}

func TestScraperErrorDoesNotDuplicateMessage(t *testing.T) {
	_, err := ParseTarget("https://www.threads.com/@user/post/DhXc7tbEfZ6", models.PlatformInstagram)
	if err == nil {
		t.Fatalf("expected error for mismatched host")
	}
	want := `unsupported host "www.threads.com": expected an instagram.com URL`
	if err.Error() != want {
		t.Fatalf("got error %q, want %q", err.Error(), want)
	}
}
