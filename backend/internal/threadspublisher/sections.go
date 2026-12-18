package threadspublisher

import (
	"regexp"
	"strings"
)

// section is one part of a vacancy description: a heading such as
// "Обязанности" and its points.
type section struct {
	Title string
	Items []string
	rank  int
}

var bulletPrefix = regexp.MustCompile(`^\s*(?:[-–—•*·▪●]|\d{1,2}[.)])\s+`)

// parseSections reads a description written as "## Heading" / "Heading:"
// lines and "- point" lines. Text with no headings becomes one untitled
// section, split into points at ";" and at known headings inside the text.
func parseSections(desc string) []section {
	desc = cutTail(strings.ReplaceAll(desc, "\r", ""))
	sections := []section{}
	current := section{}
	flush := func() {
		if len(current.Items) > 0 {
			current.rank = rankOf(current.Title)
			sections = append(sections, current)
		}
		current = section{}
	}
	for _, raw := range strings.Split(desc, "\n") {
		line := strings.Join(strings.Fields(raw), " ")
		if line == "" {
			continue
		}
		if title, ok := headingOf(line); ok {
			flush()
			current.Title = title
			continue
		}
		if bulletPrefix.MatchString(line) {
			current.Items = append(current.Items, trimPoint(bulletPrefix.ReplaceAllString(line, "")))
			continue
		}
		for _, part := range splitInline(line) {
			if title, ok := headingOf(part); ok {
				flush()
				current.Title = title
				continue
			}
			current.Items = append(current.Items, trimPoint(part))
		}
	}
	flush()
	out := sections[:0]
	for _, s := range sections {
		items := s.Items[:0]
		for _, item := range s.Items {
			if item != "" {
				items = append(items, item)
			}
		}
		if s.Items = items; len(items) > 0 {
			out = append(out, s)
		}
	}
	return out
}

var inlineHeadings = regexp.MustCompile(`(?i)(обязанности:|требования:|условия:|мы предлагаем:|мы ждем от тебя|мы ждём от тебя|мы ждем от вас|мы ждём от вас|будет преимуществом|что нужно делать:|задачи:|важно, чтобы у вас были:|вам предстоит:)`)

// splitInline cuts a long one-line description into points: at known headings
// and at ";".
func splitInline(line string) []string {
	marked := inlineHeadings.ReplaceAllString(line, "\x00$1\x00")
	parts := []string{}
	for _, chunk := range strings.Split(marked, "\x00") {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		if _, ok := headingOf(chunk); ok {
			parts = append(parts, chunk)
			continue
		}
		for _, piece := range strings.Split(chunk, ";") {
			if piece = strings.TrimSpace(piece); piece != "" {
				parts = append(parts, piece)
			}
		}
	}
	return parts
}

// headingOf reports whether a line is a section heading and returns its text.
func headingOf(line string) (string, bool) {
	if strings.HasPrefix(line, "#") {
		return strings.TrimRight(strings.TrimSpace(strings.TrimLeft(line, "# ")), ":"), true
	}
	lower := strings.ToLower(line)
	if inlineHeadings.MatchString(lower) && len([]rune(line)) <= 40 && inlineHeadings.FindStringIndex(lower)[0] == 0 {
		return strings.TrimRight(line, ": "), true
	}
	if strings.HasSuffix(line, ":") && len([]rune(line)) <= 50 && !bulletPrefix.MatchString(line) {
		return strings.TrimRight(line, ": "), true
	}
	return "", false
}

func trimPoint(point string) string {
	point = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(point), ";,."))
	if r := []rune(point); len(r) > 0 {
		return strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return point
}

// rankOf puts duties first, then requirements, then conditions.
func rankOf(title string) int {
	t := strings.ToLower(title)
	switch {
	case strings.Contains(t, "обязан") || strings.Contains(t, "предстоит") || strings.Contains(t, "задач") || strings.Contains(t, "делать") || strings.Contains(t, "міндет"):
		return 0
	case strings.Contains(t, "требован") || strings.Contains(t, "ждем") || strings.Contains(t, "ждём") || strings.Contains(t, "важно") || strings.Contains(t, "навык") || strings.Contains(t, "талап") || strings.Contains(t, "ожида"):
		return 1
	case strings.Contains(t, "услови") || strings.Contains(t, "предлага") || strings.Contains(t, "понравятся"):
		return 3
	case strings.Contains(t, "преимуществ"):
		return 2
	}
	return 4
}

func cutTail(desc string) string {
	lower := strings.ToLower(desc)
	for _, marker := range tailMarkers {
		if i := strings.Index(lower, marker); i > 0 {
			desc, lower = desc[:i], lower[:i]
		}
	}
	return desc
}

// sectionIcon marks each part of the post.
func sectionIcon(rank int) string {
	switch rank {
	case 0:
		return "📋"
	case 1:
		return "✅"
	case 3:
		return "🎁"
	}
	return "📌"
}

func sectionTitle(s section) string {
	if s.Title != "" {
		return s.Title
	}
	return "О вакансии"
}

// fitSections fills the post round by round: the first point of every
// section, then the second, and so on, so duties, requirements and conditions
// all show up. Sections stay in order (duties first), each its own paragraph.
func fitSections(head string, sections []section) string {
	titled := false
	for _, s := range sections {
		titled = titled || s.Title != ""
	}
	ordered := make([]section, 0, len(sections))
	for _, s := range sections {
		// Untitled lines next to real sections are page leftovers.
		if s.Title != "" || !titled {
			ordered = append(ordered, s)
		}
	}
	for i := 1; i < len(ordered); i++ {
		for j := i; j > 0 && ordered[j].rank < ordered[j-1].rank; j-- {
			ordered[j], ordered[j-1] = ordered[j-1], ordered[j]
		}
	}
	const perSection = 4
	taken := make([]int, len(ordered))
	render := func(taken []int) string {
		text := head
		for i, s := range ordered {
			if taken[i] == 0 {
				continue
			}
			text += "\n\n" + sectionIcon(s.rank) + " " + clean(sectionTitle(s), 50) + ":"
			for _, item := range s.Items[:taken[i]] {
				text += "\n• " + clean(item, 90)
			}
		}
		return text
	}
	for round := 0; round < perSection; round++ {
		for i := range ordered {
			if taken[i] != round || round >= len(ordered[i].Items) {
				continue
			}
			taken[i]++
			if Length(render(taken)) > MaxPostLength {
				taken[i]--
			}
		}
	}
	return render(taken)
}
