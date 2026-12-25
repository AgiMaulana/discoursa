package xsource

import "testing"

func TestMatchURL(t *testing.T) {
	yes := []string{
		"https://x.com/user/status/123456789012345",
		"https://www.x.com/user/status/123456789012345",
		"https://mobile.x.com/user/status/123456789012345",
		"https://twitter.com/user/status/123456789012345",
		"https://mobile.twitter.com/user/status/123456789012345",
		"x.com/user/status/123456789012345",
		"twitter.com/i/web/status/123456789012345",
	}
	for _, u := range yes {
		if !MatchURL(u) {
			t.Errorf("MatchURL(%q) = false, want true", u)
		}
	}

	no := []string{
		"",
		"https://www.instagram.com/p/C_abc12345/",
		"https://example.com/user/status/123456789012345",
		"C_abc12345",
		"123456789012345",
	}
	for _, u := range no {
		if MatchURL(u) {
			t.Errorf("MatchURL(%q) = true, want false", u)
		}
	}
}

func TestNormalizeTarget(t *testing.T) {
	cases := []struct {
		in        string
		wantID    string
		wantCanon string
		wantErr   bool
	}{
		{
			in:        "https://x.com/golang/status/1845678901234567890",
			wantID:    "1845678901234567890",
			wantCanon: "https://x.com/golang/status/1845678901234567890",
		},
		{
			in:        "https://twitter.com/golang/status/1845678901234567890/photo/1?s=20&t=abc",
			wantID:    "1845678901234567890",
			wantCanon: "https://x.com/golang/status/1845678901234567890",
		},
		{
			in:        "https://x.com/i/web/status/1845678901234567890",
			wantID:    "1845678901234567890",
			wantCanon: "https://x.com/i/status/1845678901234567890",
		},
		{
			in:        "1845678901234567890",
			wantID:    "1845678901234567890",
			wantCanon: "https://x.com/i/status/1845678901234567890",
		},
		{in: "", wantErr: true},
		{in: "https://x.com/golang", wantErr: true},
		{in: "https://instagram.com/p/C_abc123/", wantErr: true},
	}

	for _, tc := range cases {
		got, err := NormalizeTarget(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeTarget(%q) expected error, got %+v", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeTarget(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got.TweetID != tc.wantID || got.CanonicalURL != tc.wantCanon {
			t.Errorf("NormalizeTarget(%q) = {ID:%q, Canon:%q}, want {ID:%q, Canon:%q}",
				tc.in, got.TweetID, got.CanonicalURL, tc.wantID, tc.wantCanon)
		}
	}
}
