package main

import (
	"regexp"
	"strings"
	"unicode"
)

const redacted = "<REDACTED>"

// issuedShapes are tokens known by their own prefix, safe to blank in any text.
var issuedShapes = []*regexp.Regexp{
	regexp.MustCompile(`lin_(?:api|oauth)_[A-Za-z0-9_-]{4,}`),
	// A JWT, or one cut short by the edge of the screen.
	regexp.MustCompile(`eyJ[A-Za-z0-9_-]{16,}(?:\.[A-Za-z0-9_-]*)*`),
	regexp.MustCompile(`(?:gh[pousr]_|github_pat_|sk-ant-|tskey-|xox[abposr]-)[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
}

// tokenShapes are what a linked host is shown only as redacted. A pattern's first group,
// when it has one, is the secret, and the rest is a label that stays readable.
var tokenShapes = append([]*regexp.Regexp{
	regexp.MustCompile(`(?i)bearer\s*([A-Za-z0-9._~+/=-]{8,})`),
	// A named assignment or flag, ATERM_SESSION_TOKEN=x and --api-key=x among them.
	regexp.MustCompile(`(?i)(?:token|secret|passw(?:or)?d|api[_-]?key)["']?\s*[=:]\s*["']?([^\s"']{8,})`),
}, issuedShapes...)

// isGutter is what a harness draws around a row, and not part of what the row says.
func isGutter(r rune) bool {
	return unicode.IsSpace(r) || r == '|' || (r >= 0x2500 && r <= 0x257f)
}

// redactScreen is rows with every token shape replaced. A wrapped value is matched over
// its rows, so it also takes the word after a value that ends a row.
func redactScreen(rows []string) []string {
	var joined strings.Builder
	// Row i's text is rows[i][head[i]:head[i]+size[i]], at joined[start[i]:].
	head, size, start := make([]int, len(rows)), make([]int, len(rows)), make([]int, len(rows))
	for index, row := range rows {
		body := strings.TrimLeftFunc(row, isGutter)
		head[index] = len(row) - len(body)
		body = strings.TrimRightFunc(body, isGutter)
		size[index], start[index] = len(body), joined.Len()
		joined.WriteString(body)
		if body == "" {
			// A blank row ends a paragraph, and no value is wrapped over one.
			joined.WriteByte('\n')
		}
	}
	text := joined.String()
	secret := make([]bool, len(text))
	mark := func(part string, at int) {
		for _, shape := range tokenShapes {
			for _, found := range shape.FindAllStringSubmatchIndex(part, -1) {
				from, to := found[0], found[1]
				if len(found) > 2 {
					from, to = found[2], found[3]
				}
				for i := from; i < to; i++ {
					secret[at+i] = true
				}
			}
		}
	}
	mark(text, 0)
	// And each row alone, where joining took away the space a pattern starts after.
	for index := range rows {
		mark(text[start[index]:start[index]+size[index]], start[index])
	}

	shown := make([]string, len(rows))
	for index, row := range rows {
		var line strings.Builder
		line.WriteString(row[:head[index]])
		inside := false
		for i := 0; i < size[index]; i++ {
			switch {
			case !secret[start[index]+i]:
				line.WriteByte(text[start[index]+i])
				inside = false
			case !inside:
				line.WriteString(redacted)
				inside = true
			}
		}
		line.WriteString(row[head[index]+size[index]:])
		shown[index] = line.String()
	}
	return shown
}
