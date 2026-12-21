package learning

import "testing"

func TestNormalizeBrandingBackgrounds(t *testing.T) {
	got := NormalizeBranding(Branding{
		Background:          "#112233",
		AvatarBackground:    "blue",
		AvatarBackgroundURL: "javascript:alert(1)",
	}, "Academy", "blue", "light")
	if got.Background != "#112233" {
		t.Fatalf("background = %q", got.Background)
	}
	if got.AvatarBackground != "" {
		t.Fatalf("invalid avatar color kept: %q", got.AvatarBackground)
	}
	if got.AvatarBackgroundURL != "" {
		t.Fatalf("unsafe avatar image kept: %q", got.AvatarBackgroundURL)
	}

	got = NormalizeBranding(Branding{
		AvatarBackground:    "#0b1120",
		AvatarBackgroundURL: "https://cdn.example.com/office.jpg",
	}, "Academy", "blue", "light")
	if got.AvatarBackground != "#0b1120" || got.AvatarBackgroundURL != "https://cdn.example.com/office.jpg" {
		t.Fatalf("valid avatar background dropped: %+v", got)
	}

	got = NormalizeBranding(Branding{AvatarBackgroundURL: `https://cdn.example.com/x.jpg")`}, "Academy", "blue", "light")
	if got.AvatarBackgroundURL != "" {
		t.Fatalf("quoted avatar image kept: %q", got.AvatarBackgroundURL)
	}
}
