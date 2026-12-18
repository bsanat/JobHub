package assistant

import (
	"sort"
	"strings"
	"unicode"

	"jobhub-ai/backend/internal/candidates"
)

// PromptJobs is how many vacancies go into one request. Sending the whole pool
// made Gemini take over two minutes; the closest few dozen answer in seconds
// and give better matches.
const PromptJobs = 40

// rankJobs keeps the vacancies that look closest to the profile: words of the
// desired and current position, roles, categories and skills found in the
// title count most, in the description less, and the person's city adds a
// little. Ties keep the pool order (newest first), so a nearly empty profile
// gets the newest vacancies.
func rankJobs(p candidates.Profile, jobs []Job, limit int) []Job {
	if len(jobs) <= limit {
		return jobs
	}
	strong := stems(append([]string{p.DesiredPosition, p.CurrentPosition}, p.PreferredRoles...)...)
	weak := stems(append(append(append([]string{}, p.Skills...), p.PreferredCategories...), workSkills(p)...)...)
	cities := stems(append([]string{p.City}, p.PreferredLocations...)...)

	type scored struct {
		job   Job
		score int
		order int
	}
	list := make([]scored, len(jobs))
	for i, job := range jobs {
		title := stemSet(job.Title)
		text := stemSet(job.Category + " " + job.Description)
		score := 0
		for s := range strong {
			if title[s] {
				score += 6
			} else if text[s] {
				score += 2
			}
		}
		for s := range weak {
			if title[s] {
				score += 3
			} else if text[s] {
				score++
			}
		}
		place := stemSet(job.City)
		for s := range cities {
			if place[s] {
				score += 2
				break
			}
		}
		list[i] = scored{job: job, score: score, order: i}
	}
	sort.SliceStable(list, func(a, b int) bool { return list[a].score > list[b].score })
	out := make([]Job, 0, limit)
	for _, item := range list[:limit] {
		out = append(out, item.job)
	}
	return out
}

func workSkills(p candidates.Profile) []string {
	out := []string{}
	for _, w := range p.WorkExperience {
		out = append(out, w.Position)
		out = append(out, w.Skills...)
	}
	return out
}

// stopWords are words too common in vacancies to tell them apart.
var stopWords = map[string]bool{
	"менед": true, "специ": true, "работ": true, "опыт": true, "компа": true, "отдел": true,
	"senio": true, "junio": true, "middl": true, "главн": true, "ведущ": true, "старш": true,
}

func stems(values ...string) map[string]bool {
	out := map[string]bool{}
	for _, v := range values {
		for s := range stemSet(v) {
			if !stopWords[s] {
				out[s] = true
			}
		}
	}
	return out
}

// stemSet splits text into lower-case words and cuts each to five letters, a
// rough stem that matches Russian and Kazakh word forms ("аналитик",
// "аналитика", "аналитиков").
func stemSet(text string) map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#'
	}) {
		runes := []rune(word)
		if len(runes) < 2 {
			continue
		}
		if len(runes) > 5 {
			runes = runes[:5]
		}
		out[string(runes)] = true
	}
	return out
}
