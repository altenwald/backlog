//go:build darwin

package desktop

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/altenwald/backlog/pkg/version"
)

// ShowAbout opens AppKit's independent About window on the UI thread.
// AppKit supplies the bundle icon and handles window lifetime, links and theme.
func ShowAbout() bool {
	if objcLib == nil {
		if err := initObjC(); err != nil {
			return false
		}
	}
	pool := send(cls("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	app := send(cls("NSApplication"), "sharedApplication")
	options := send(cls("NSMutableDictionary"), "dictionary")
	for key, value := range map[string]string{
		"ApplicationName":    "Backlog",
		"ApplicationVersion": version.Version,
		"Version":            version.GitCommit,
		"Copyright":          "Copyright © 2026 Altenwald",
	} {
		send(options, "setObject:forKey:", str(value), str(key))
	}
	image := send(app, "applicationIconImage")
	if image != 0 {
		send(options, "setObject:forKey:", image, str("ApplicationIcon"))
	}
	credits := aboutCreditsRTF(version.BuildDate)
	data := send(send(cls("NSData"), "alloc"), "initWithBase64EncodedString:options:", str(base64.StdEncoding.EncodeToString([]byte(credits))), uintptr(0))
	defer send(data, "release")
	attributed := send(send(cls("NSAttributedString"), "alloc"), "initWithRTF:documentAttributes:", data, uintptr(0))
	if attributed != 0 {
		defer send(attributed, "release")
		send(options, "setObject:forKey:", attributed, str("Credits"))
	}
	send(app, "activateIgnoringOtherApps:", uintptr(1))
	send(app, "orderFrontStandardAboutPanelWithOptions:", options)
	return true
}
func aboutCreditsRTF(buildDate string) string {
	escape := strings.NewReplacer(`\`, `\\`, `{`, `\{`, `}`, `\}`)
	return fmt.Sprintf(`{\rtf1\ansi\deff0{\fonttbl{\f0 Helvetica;}}\qc\f0\fs24
Task and priority management for developers and AI agents.\par
Projects, specifications, progress and AI usage.\par\par
{\field{\*\fldinst HYPERLINK "https://github.com/altenwald/backlog"}{\fldrslt Backlog website}}\par
{\field{\*\fldinst HYPERLINK "https://github.com/altenwald/backlog/blob/main/LICENSE"}{\fldrslt MIT License}}\par\par
\fs20 Built: %s\par
}`, escape.Replace(buildDate))
}
