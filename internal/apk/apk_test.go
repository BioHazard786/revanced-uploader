package apk

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		want Info
	}{
		{"twitter-piko-v12.29.1-prod.01-all.apk", Info{"Twitter", "12.29.1-prod.01", "all"}},
		{"googlephotos-devanced-v7.92.0.977185651-all.apk", Info{"Google Photos", "7.92.0.977185651", "all"}},
		{"googlephotos-revanced-v7.88.0.966185373-all.apk", Info{"Google Photos", "7.88.0.966185373", "all"}},
		{"music-morphe-v9.20.53-arm64-v8a.apk", Info{"Music", "9.20.53", "arm64-v8a"}},
		{"youtube-morphe-v21.16.256-all.apk", Info{"YouTube", "21.16.256", "all"}},
		{"reddit-morphe-v2026.24.0-all.apk", Info{"Reddit", "2026.24.0", "all"}},
		{"youtube-v21.16.256-all.apk", Info{"YouTube", "21.16.256", "all"}},
		{"unknown_custom_file.apk", Info{"unknown_custom_file", "unknown", "unknown"}},
		// all known upstream releases
		{"googlephotos-devanced-v7.80.0.929302933-all.apk", Info{"Google Photos", "7.80.0.929302933", "all"}},
		{"googlephotos-devanced-v7.91.0.973540846-all.apk", Info{"Google Photos", "7.91.0.973540846", "all"}},
		{"googlephotos-revanced-v7.90.0.971743778-all.apk", Info{"Google Photos", "7.90.0.971743778", "all"}},
		{"music-morphe-v9.15.51-arm-v7a.apk", Info{"Music", "9.15.51", "arm-v7a"}},
		{"music-morphe-v9.15.51-arm64-v8a.apk", Info{"Music", "9.15.51", "arm64-v8a"}},
		{"music-morphe-v9.20.53-arm-v7a.apk", Info{"Music", "9.20.53", "arm-v7a"}},
		{"reddit-morphe-v2026.14.0-all.apk", Info{"Reddit", "2026.14.0", "all"}},
		{"twitter-piko-v12.22.0-prod.01-all.apk", Info{"Twitter", "12.22.0-prod.01", "all"}},
		{"twitter-piko-v12.24.0-prod.02-all.apk", Info{"Twitter", "12.24.0-prod.02", "all"}},
		{"twitter-piko-v12.25.2-prod.01-all.apk", Info{"Twitter", "12.25.2-prod.01", "all"}},
		{"twitter-piko-v12.27.0-prod.01-all.apk", Info{"Twitter", "12.27.0-prod.01", "all"}},
		{"twitter-piko-v12.28.0-prod.01-all.apk", Info{"Twitter", "12.28.0-prod.01", "all"}},
		{"youtube-morphe-v21.04.223-all.apk", Info{"YouTube", "21.04.223", "all"}},
		{"youtube-morphe-v21.07.247-all.apk", Info{"YouTube", "21.07.247", "all"}},
		{"youtube-morphe-v21.13.164-all.apk", Info{"YouTube", "21.13.164", "all"}},
		// fallback paths
		{"my-cool-app-morphe-v1.2-weird.apk", Info{"My Cool App", "1.2", "weird"}},
		{"foo-v2.0-arm64-v8a-extra.apk", Info{"Foo", "2.0-arm64-v8a", "extra"}},
		{"bar-v3.0.apk", Info{"Bar", "3.0", "unknown"}},
		{"-v1-all.apk", Info{"", "1", "all"}},
	}
	for _, tt := range tests {
		if got := Parse(tt.name); got != tt.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestCaption(t *testing.T) {
	tests := []struct {
		name string
		size int64
		tag  string
		want []string
	}{
		{"twitter-piko-v12.29.1-prod.01-all.apk", 50 << 20, "20221066", []string{
			"🐦 <b>Twitter ReVanced</b>", "📌 Version: <code>v12.29.1-prod.01</code>", "🏗️ Arch: <code>all</code>",
			"🏷️ Tag: <code>20221066</code>", "📏 Size: <code>50.0 MB</code>",
		}},
		{"googlephotos-devanced-v7.92.0.977185651-all.apk", 80 << 20, "1", []string{
			"📷 <b>Google Photos ReVanced</b>", "📌 Version: <code>v7.92.0.977185651</code>",
		}},
		{"music-morphe-v9.20.53-arm64-v8a.apk", 30 << 20, "1", []string{"🎵 <b>Music ReVanced</b>", "<code>arm64-v8a</code>"}},
		{"youtube-morphe-v21.16.256-all.apk", 120 << 20, "1", []string{"▶️ <b>YouTube ReVanced</b>"}},
		{"reddit-morphe-v2026.24.0-all.apk", 60 << 20, "1", []string{"🤖 <b>Reddit ReVanced</b>"}},
		{"unknown_custom_file.apk", 10 << 20, "123", []string{"📦 <b>unknown_custom_file ReVanced</b>", "📌 Version: <code>unknown</code>"}},
		{"photos-thing-v1-all.apk", 1, "1", []string{"📷 <b>Photos Thing ReVanced</b>"}}, // emoji by first word
		{"-v1-all.apk", 1, "1", []string{"📦 <b> ReVanced</b>"}},                         // empty app name: Python crashed here
		{"a<b>&c-v1-all.apk", 1, `<i>"x"`, []string{
			"<b>A&lt;B&gt;&amp;C ReVanced</b>", "Tag: <code>&lt;i&gt;&#34;x&#34;</code>",
		}},
	}
	for _, tt := range tests {
		got := Caption(tt.name, tt.size, tt.tag)
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("Caption(%q) = %q, missing %q", tt.name, got, w)
			}
		}
	}
}
