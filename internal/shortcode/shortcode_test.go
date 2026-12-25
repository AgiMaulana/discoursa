package shortcode

import "testing"

func TestExtract(t *testing.T) {
	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{"https://www.instagram.com/p/CBHH2KjI6BW/", "CBHH2KjI6BW", false},
		{"https://instagram.com/reel/CBHH2KjI6BW/?utm_source=ig_web", "CBHH2KjI6BW", false},
		{"https://www.instagram.com/reels/CBHH2KjI6BW/", "CBHH2KjI6BW", false},
		{"https://www.instagram.com/tv/CBHH2KjI6BW/", "CBHH2KjI6BW", false},
		{"https://www.instagram.com/someuser/p/CBHH2KjI6BW/", "CBHH2KjI6BW", false},
		{"instagram.com/p/CBHH2KjI6BW", "CBHH2KjI6BW", false},
		{"CBHH2KjI6BW", "CBHH2KjI6BW", false},
		{"", "", true},
		{"https://example.com/p/CBHH2KjI6BW/", "", true},
		{"https://www.instagram.com/explore/", "", true},
	}

	for _, tc := range tests {
		got, err := Extract(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Errorf("Extract(%q) expected error, got %q", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Extract(%q) unexpected error: %v", tc.input, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Extract(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestShortcodeMediaIDRoundTrip(t *testing.T) {
	codes := []string{"CBHH2KjI6BW", "B_2abc123_-", "C1234567890"}
	for _, code := range codes {
		mediaID, err := ToMediaID(code)
		if err != nil {
			t.Fatalf("ToMediaID(%q) error: %v", code, err)
		}
		back, err := FromMediaID(mediaID)
		if err != nil {
			t.Fatalf("FromMediaID(%q) error: %v", mediaID, err)
		}
		if back != code {
			t.Errorf("round-trip %q -> %q -> %q", code, mediaID, back)
		}
	}

	// Private-account long shortcode (>28 chars) uses first 11 chars
	longCode := "CBHH2KjI6BW12345678901234567890"
	idLong, err := ToMediaID(longCode)
	if err != nil {
		t.Fatalf("ToMediaID(long) error: %v", err)
	}
	idShort, _ := ToMediaID("CBHH2KjI6BW")
	if idLong != idShort {
		t.Errorf("long shortcode media ID = %q, want %q", idLong, idShort)
	}
}

func TestNormalize(t *testing.T) {
	target, err := Normalize("https://www.instagram.com/reel/CBHH2KjI6BW/")
	if err != nil {
		t.Fatalf("Normalize error: %v", err)
	}
	if target.Shortcode != "CBHH2KjI6BW" {
		t.Errorf("Shortcode = %q", target.Shortcode)
	}
	if target.CanonicalURL != "https://www.instagram.com/p/CBHH2KjI6BW/" {
		t.Errorf("CanonicalURL = %q", target.CanonicalURL)
	}
	if target.MediaID == "" {
		t.Errorf("MediaID should not be empty")
	}
	if target.Format != "reel" {
		t.Errorf("Format = %q, want reel", target.Format)
	}
	if target.OriginalURL != "https://www.instagram.com/reel/CBHH2KjI6BW/" {
		t.Errorf("OriginalURL = %q", target.OriginalURL)
	}
}
