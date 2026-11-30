// Package apk parses release APK filenames and builds Telegram captions.
package apk

import (
	"cmp"
	"fmt"
	"html"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Arch can be multi-segment (arm64-v8a, arm-v7a), so it is matched against a fixed list.
var (
	patchers = byLengthDesc("morphe", "piko", "devanced", "revanced")
	archs    = byLengthDesc("arm64-v8a", "arm-v7a", "armeabi-v7a", "armeabi", "arm64", "arm",
		"x86_64", "x86", "x64", "universal", "all")
)

var displayNames = map[string]string{
	"googlephotos":  "Google Photos",
	"google-photos": "Google Photos",
	"youtube":       "YouTube",
	"youtube-music": "YouTube Music",
	"music":         "Music",
	"reddit":        "Reddit",
	"twitter":       "Twitter",
	"tiktok":        "TikTok",
	"twitch":        "Twitch",
}

var emojis = map[string]string{
	"youtube":       "▶️",
	"music":         "🎵",
	"reddit":        "🤖",
	"twitter":       "🐦",
	"tiktok":        "🎶",
	"google photos": "📷",
	"googlephotos":  "📷",
	"google":        "📷",
	"photos":        "📷",
	"twitch":        "🟣",
}

// <app>[-<patcher>]-v<version>-<arch>.apk, e.g. music-morphe-v9.20.53-arm64-v8a.apk
var filenameRE = regexp.MustCompile(`(?i)^(?P<app>.+?)(?:-(?:` + strings.Join(patchers, "|") +
	`))?-v(?P<version>.+)-(?P<arch>` + strings.Join(archs, "|") + `)\.apk$`)

func byLengthDesc(s ...string) []string {
	slices.SortFunc(s, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	return s
}

// Info is what a filename tells about an APK.
type Info struct {
	App, Version, Arch string
}

// Parse extracts app name, version and architecture from an APK filename.
// Unknown parts are "unknown".
func Parse(filename string) Info {
	if m := filenameRE.FindStringSubmatch(filename); m != nil {
		return Info{
			App:     displayName(m[filenameRE.SubexpIndex("app")]),
			Version: strings.TrimPrefix(m[filenameRE.SubexpIndex("version")], "v"),
			Arch:    m[filenameRE.SubexpIndex("arch")],
		}
	}

	// Fallback for unexpected naming schemes.
	stem := strings.TrimSuffix(filename, path.Ext(filename))
	prefix, versionArch, ok := strings.Cut(stem, "-v")
	if !ok {
		return Info{App: stem, Version: "unknown", Arch: "unknown"}
	}
	for _, p := range patchers {
		if strings.HasSuffix(strings.ToLower(prefix), "-"+p) {
			prefix = prefix[:len(prefix)-len(p)-1]
			break
		}
	}
	ver, arch := splitVersionArch(versionArch)
	return Info{App: displayName(prefix), Version: strings.TrimPrefix(ver, "v"), Arch: arch}
}

// splitVersionArch splits "9.15.51-arm64-v8a" into "9.15.51" and "arm64-v8a".
func splitVersionArch(s string) (version, arch string) {
	for _, a := range archs {
		if strings.HasSuffix(strings.ToLower(s), "-"+a) {
			if v := s[:len(s)-len(a)-1]; v != "" {
				return v, a
			}
		}
	}
	if i := strings.LastIndexByte(s, '-'); i > 0 && i < len(s)-1 {
		return s[:i], s[i+1:]
	}
	return s, "unknown"
}

func displayName(raw string) string {
	if n, ok := displayNames[strings.ToLower(strings.TrimSpace(raw))]; ok {
		return n
	}
	return title(strings.ReplaceAll(raw, "-", " "))
}

// title matches Python's str.title: upper-case a letter that follows a non-letter, lower-case the rest.
func title(s string) string {
	prevLetter := false
	return strings.Map(func(r rune) rune {
		first := unicode.IsLetter(r) && !prevLetter
		prevLetter = unicode.IsLetter(r)
		if first {
			return unicode.ToTitle(r)
		}
		return unicode.ToLower(r)
	}, s)
}

// Caption is the HTML caption posted with an APK.
func Caption(filename string, size int64, tag string) string {
	info := Parse(filename)
	emoji, ok := emojis[strings.ToLower(info.App)]
	if !ok {
		emoji = "📦"
		if f := strings.Fields(info.App); len(f) > 0 {
			emoji = cmp.Or(emojis[strings.ToLower(f[0])], emoji)
		}
	}
	version := info.Version
	if version != "unknown" {
		version = "v" + version
	}
	e := html.EscapeString
	return fmt.Sprintf("%s <b>%s ReVanced</b>\n"+
		"📌 Version: <code>%s</code>\n"+
		"🏗️ Arch: <code>%s</code>\n"+
		"🏷️ Tag: <code>%s</code>\n"+
		"📏 Size: <code>%.1f MB</code>",
		emoji, e(info.App), e(version), e(info.Arch), e(tag), float64(size)/(1024*1024))
}
