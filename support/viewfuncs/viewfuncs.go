// Package viewfuncs adds WifiMon's formatting helpers to every view.
package viewfuncs

import (
	"fmt"
	"html/template"
	"strings"
	"time"

	"app/models"
	"app/services"
)

func Funcs(cfg func() *services.WifiMon) template.FuncMap {
	return template.FuncMap{
		"local": func(layout string, t any) string {
			tm, ok := asTime(t)
			if !ok {
				return "-"
			}
			return tm.In(cfg().Location).Format(layout)
		},
		"ago":         ago,
		"mbps":        Mbps,
		"bytes":       Bytes,
		"portLabel":   models.PortLabel,
		"slotLabel":   models.SlotLabel,
		"sourceLabel": models.SourceLabel,
		"dayName":     models.DayName,
		"str": func(s *string) string {
			if s == nil {
				return ""
			}
			return *s
		},
		"i64": func(p *int64) int64 {
			if p == nil {
				return 0
			}
			return *p
		},
		"icon":      Icon,
		"hasPrefix": func(s any, prefix string) bool { v, _ := s.(string); return strings.HasPrefix(v, prefix) },
	}
}

func asTime(t any) (time.Time, bool) {
	switch v := t.(type) {
	case time.Time:
		return v, !v.IsZero()
	case *time.Time:
		if v == nil || v.IsZero() {
			return time.Time{}, false
		}
		return *v, true
	}
	return time.Time{}, false
}

func ago(t any) string {
	tm, ok := asTime(t)
	if !ok {
		return "-"
	}
	d := time.Since(tm)
	switch {
	case d < time.Minute:
		return "baru saja"
	case d < time.Hour:
		return fmt.Sprintf("%d menit lalu", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d jam lalu", int(d.Hours()))
	}
	return fmt.Sprintf("%d hari lalu", int(d.Hours()/24))
}

// Mbps formats bits per second.
func Mbps(bps float64) string {
	switch {
	case bps >= 1e6:
		return fmt.Sprintf("%.1f Mbps", bps/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.0f kbps", bps/1e3)
	}
	return fmt.Sprintf("%.0f bps", bps)
}

// Bytes formats a byte count.
func Bytes(n int64) string {
	f := float64(n)
	switch {
	case f >= 1<<30:
		return fmt.Sprintf("%.2f GB", f/(1<<30))
	case f >= 1<<20:
		return fmt.Sprintf("%.1f MB", f/(1<<20))
	case f >= 1<<10:
		return fmt.Sprintf("%.0f KB", f/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

var icons = map[string]string{
	"dashboard": `<rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/>`,
	"devices":   `<rect x="5" y="2" width="14" height="20" rx="2"/><path d="M12 18h.01"/>`,
	"calendar":  `<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>`,
	"chart":     `<path d="M3 3v18h18"/><path d="m7 15 4-4 3 3 5-6"/>`,
	"globe":     `<circle cx="12" cy="12" r="10"/><path d="M2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20"/>`,
	"list":      `<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>`,
	"wifi":      `<path d="M5 12.55a11 11 0 0 1 14 0M1.42 9a16 16 0 0 1 21.16 0M8.53 16.11a6 6 0 0 1 6.95 0M12 20h.01"/>`,
	"wifi-off":  `<path d="m2 2 20 20M8.5 16.5a5 5 0 0 1 7 0M2 8.82a15 15 0 0 1 4.17-2.65M10.66 5c4.01-.36 8.14.9 11.34 3.76M16.85 11.25a10 10 0 0 1 2.22 1.68M5 13a10 10 0 0 1 5.24-2.76M12 20h.01"/>`,
	"down":      `<path d="M12 5v14M19 12l-7 7-7-7"/>`,
	"up":        `<path d="M12 19V5M5 12l7-7 7 7"/>`,
	"lock":      `<rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>`,
	"unlock":    `<rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 9.9-1"/>`,
	"logout":    `<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/>`,
	"clock":     `<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>`,
	"alert":     `<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4M12 17h.01"/>`,
	"menu":      `<path d="M4 6h16M4 12h16M4 18h16"/>`,
	"search":    `<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>`,
	"trash":     `<path d="M3 6h18M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`,
	"plus":      `<path d="M12 5v14M5 12h14"/>`,
	"arrow":     `<path d="m9 18 6-6-6-6"/>`,
}

// Icon renders a 24px, stroke-2 line icon.
func Icon(name string, class ...string) template.HTML {
	cls := "h-5 w-5"
	if len(class) > 0 {
		cls = class[0]
	}
	return template.HTML(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="` + template.HTMLEscapeString(cls) + `" aria-hidden="true">` + icons[name] + `</svg>`)
}
