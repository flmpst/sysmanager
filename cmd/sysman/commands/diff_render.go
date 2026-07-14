package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func isTerminal() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

type diffEntry struct {
	Type      string `json:"type"`
	Component string `json:"component"`
	Key       string `json:"key"`
	Field     string `json:"field,omitempty"`
	Before    any    `json:"before,omitempty"`
	After     any    `json:"after,omitempty"`
	Body      string `json:"body,omitempty"`
}

type diffData struct {
	Entries []diffEntry `json:"entries"`
}

var useColor = isTerminal()

func color(c string) string {
	if !useColor {
		return ""
	}
	return c
}

const (
	cReset  = "\033[0m"
	cRed    = "\033[31m"
	cGreen  = "\033[32m"
	cCyan   = "\033[36m"
	cBold   = "\033[1m"
	cYellow = "\033[33m"
)

func RenderDiff(raw string) string {
	var d diffData
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return raw
	}
	if len(d.Entries) == 0 {
		return "  (no changes)"
	}

	var b strings.Builder
	totalIns, totalDel := 0, 0

	for _, e := range d.Entries {
		fileIns, fileDel := 0, 0

		icon := " "
		switch e.Type {
		case "added":
			icon = color(cGreen) + "+" + color(cReset)
		case "removed":
			icon = color(cRed) + "-" + color(cReset)
		case "changed":
			icon = color(cCyan) + "~" + color(cReset)
		}

		label := e.Component + "/" + e.Key
		if e.Component == "configs" {
			label = e.Key
		}
		fmt.Fprintf(&b, "  %s %s\n", icon, label)

		if e.Body != "" {
			lines := strings.Split(e.Body, "\n")
			for _, line := range lines {
				if line == "" {
					continue
				}
				op := line[0]
				text := line[1:]
				switch op {
				case '+':
					fileIns++
					fmt.Fprintf(&b, "    %s+%s%s\n", color(cGreen), text, color(cReset))
				case '-':
					fileDel++
					fmt.Fprintf(&b, "    %s-%s%s\n", color(cRed), text, color(cReset))
				case '@':
					fmt.Fprintf(&b, "    %s%s%s\n", color(cCyan), line, color(cReset))
				default:
					fmt.Fprintf(&b, "     %s%s%s\n", color(cYellow), line, color(cReset))
				}
			}
		}

		if fileIns > 0 || fileDel > 0 {
			var parts []string
			if fileIns > 0 {
				parts = append(parts, fmt.Sprintf("%d insertion%s(+)", fileIns, plural(fileIns)))
			}
			if fileDel > 0 {
				parts = append(parts, fmt.Sprintf("%d deletion%s(-)", fileDel, plural(fileDel)))
			}
			fmt.Fprintf(&b, "    %s  %s\n", color(cBold), strings.Join(parts, ", "))
			totalIns += fileIns
			totalDel += fileDel
		}
	}

	if len(d.Entries) > 1 && (totalIns > 0 || totalDel > 0) {
		var parts []string
		if totalIns > 0 {
			parts = append(parts, fmt.Sprintf("%d insertion%s(+)", totalIns, plural(totalIns)))
		}
		if totalDel > 0 {
			parts = append(parts, fmt.Sprintf("%d deletion%s(-)", totalDel, plural(totalDel)))
		}
		fmt.Fprintf(&b, "  %s%d file%s changed, %s%s\n",
			color(cBold), len(d.Entries), plural(len(d.Entries)),
			strings.Join(parts, ", "), color(cReset))
	}

	return b.String()
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
