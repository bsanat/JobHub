package assistant

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"jobhub-ai/backend/internal/candidates"
	"jobhub-ai/backend/internal/locations"
)

// ProfileDraft is what the resume says about the profile fields, already
// checked against the profile's own rules so the page can save it as is.
// Entries the rules would reject are dropped and counted in Skipped.
type ProfileDraft struct {
	CityID          string                      `json:"city_id,omitempty"`
	City            string                      `json:"city,omitempty"`
	Phone           string                      `json:"phone,omitempty"`
	BirthDate       string                      `json:"birth_date,omitempty"`
	CurrentPosition string                      `json:"current_position,omitempty"`
	DesiredPosition string                      `json:"desired_position,omitempty"`
	YearsExperience *float64                    `json:"years_experience,omitempty"`
	ExperienceLevel string                      `json:"experience_level,omitempty"`
	About           string                      `json:"about,omitempty"`
	Skills          []string                    `json:"skills"`
	Certifications  []string                    `json:"certifications"`
	Languages       []candidates.Language       `json:"languages"`
	WorkExperience  []candidates.WorkExperience `json:"work_experience"`
	Education       []candidates.Education      `json:"education"`
	GitHub          string                      `json:"github,omitempty"`
	LinkedIn        string                      `json:"linkedin,omitempty"`
	Portfolio       string                      `json:"portfolio,omitempty"`
	Website         string                      `json:"website,omitempty"`
	Skipped         int                         `json:"skipped"`
}

// draftAnswer is the model's raw reading of the resume.
type draftAnswer struct {
	City            string   `json:"city"`
	Phone           string   `json:"phone"`
	BirthDate       string   `json:"birth_date"`
	CurrentPosition string   `json:"current_position"`
	DesiredPosition string   `json:"desired_position"`
	YearsExperience float64  `json:"years_experience"`
	ExperienceLevel string   `json:"experience_level"`
	Skills          []string `json:"skills"`
	Certifications  []string `json:"certifications"`
	Languages       []struct {
		Language    string `json:"language"`
		Proficiency string `json:"proficiency"`
	} `json:"languages"`
	WorkExperience []struct {
		Company        string   `json:"company"`
		Position       string   `json:"position"`
		EmploymentType string   `json:"employment_type"`
		Start          string   `json:"start"`
		End            string   `json:"end"`
		IsCurrent      bool     `json:"is_current"`
		Description    string   `json:"description"`
		Achievements   string   `json:"achievements"`
		Skills         []string `json:"skills"`
	} `json:"work_experience"`
	Education []struct {
		Institution    string `json:"institution"`
		Degree         string `json:"degree"`
		FieldOfStudy   string `json:"field_of_study"`
		StartYear      int    `json:"start_year"`
		GraduationYear int    `json:"graduation_year"`
	} `json:"education"`
	Links []string `json:"links"`
}

const profileDraftPrompt = `

profile: the facts for the person's JobHub profile, read from the resume only (not from the profile shown in the request). Leave a field empty ("", 0 or []) when the resume does not say it; never guess.
- city: the city the person lives in. phone: as written. birth_date: YYYY-MM-DD, only if the full date is written.
- current_position: the job title they hold now; desired_position: the job they are looking for (the headline of the improved resume).
- years_experience: total years of work, counted from the dates (one decimal). experience_level: internship, junior (under 2 years), middle (2-5), senior (5+), lead (manages a team), or "".
- skills and certifications: short names. languages: proficiency is one of native, fluent, A1, A2, B1, B2, C1, C2 (basic = A2, intermediate = B1, upper-intermediate = B2, advanced = C1).
- work_experience: every job, newest first. start and end are YYYY-MM; when only the year is written use YYYY-01. is_current is true for the job they still hold (end empty). employment_type is full_time, part_time, contract, temporary or internship (full_time when not said). description is one or two sentences on the role; achievements is the improved bullets, one per line. Include the jobs you marked remove too: the person decides what to keep in the profile.
- education: start_year and graduation_year as numbers, 0 when not written; field_of_study is the speciality.
- links: every web link in the resume (GitHub, LinkedIn, portfolio, personal site).`

var profileSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"city":             map[string]any{"type": "string"},
		"phone":            map[string]any{"type": "string"},
		"birth_date":       map[string]any{"type": "string"},
		"current_position": map[string]any{"type": "string"},
		"desired_position": map[string]any{"type": "string"},
		"years_experience": map[string]any{"type": "number"},
		"experience_level": map[string]any{"type": "string", "enum": []string{"", "internship", "junior", "middle", "senior", "lead"}},
		"skills":           stringList,
		"certifications":   stringList,
		"languages": map[string]any{"type": "array", "items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"language":    map[string]any{"type": "string"},
				"proficiency": map[string]any{"type": "string", "enum": []string{"native", "fluent", "A1", "A2", "B1", "B2", "C1", "C2"}},
			},
			"required":             []string{"language", "proficiency"},
			"additionalProperties": false,
		}},
		"work_experience": map[string]any{"type": "array", "items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"company":         map[string]any{"type": "string"},
				"position":        map[string]any{"type": "string"},
				"employment_type": map[string]any{"type": "string", "enum": []string{"full_time", "part_time", "contract", "temporary", "internship"}},
				"start":           map[string]any{"type": "string"},
				"end":             map[string]any{"type": "string"},
				"is_current":      map[string]any{"type": "boolean"},
				"description":     map[string]any{"type": "string"},
				"achievements":    map[string]any{"type": "string"},
				"skills":          stringList,
			},
			"required":             []string{"company", "position", "employment_type", "start", "end", "is_current", "description", "achievements", "skills"},
			"additionalProperties": false,
		}},
		"education": map[string]any{"type": "array", "items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"institution":     map[string]any{"type": "string"},
				"degree":          map[string]any{"type": "string"},
				"field_of_study":  map[string]any{"type": "string"},
				"start_year":      map[string]any{"type": "integer"},
				"graduation_year": map[string]any{"type": "integer"},
			},
			"required":             []string{"institution", "degree", "field_of_study", "start_year", "graduation_year"},
			"additionalProperties": false,
		}},
		"links": stringList,
	},
	"required":             []string{"city", "phone", "birth_date", "current_position", "desired_position", "years_experience", "experience_level", "skills", "certifications", "languages", "work_experience", "education", "links"},
	"additionalProperties": false,
}

// cleanDraft keeps only what the profile form would accept.
func cleanDraft(in draftAnswer, about string, now time.Time) ProfileDraft {
	out := ProfileDraft{
		CurrentPosition: clip(in.CurrentPosition, 120),
		DesiredPosition: clip(in.DesiredPosition, 120),
		About:           clip(about, 3000),
		Skills:          clipList(in.Skills, 40, 60),
		Certifications:  clipList(in.Certifications, 20, 160),
		Languages:       []candidates.Language{},
		WorkExperience:  []candidates.WorkExperience{},
		Education:       []candidates.Education{},
	}
	if city := strings.TrimSpace(in.City); city != "" {
		if id := locations.Normalize(city); id != "" {
			out.CityID, out.City = id, locations.Name(id, "en")
		} else {
			out.City = clip(city, 80)
		}
	}
	if phone, err := candidates.NormalizePhone(in.Phone); err == nil {
		out.Phone = phone
	} else {
		out.Skipped++
	}
	if d, err := time.Parse("2006-01-02", strings.TrimSpace(in.BirthDate)); err == nil && d.Year() >= 1900 && d.Before(now) {
		out.BirthDate = d.Format("2006-01-02")
	}
	if in.YearsExperience > 0 && in.YearsExperience <= 80 {
		years := float64(int(in.YearsExperience*10+0.5)) / 10
		out.YearsExperience = &years
	}
	if slices.Contains([]string{"internship", "junior", "middle", "senior", "lead"}, in.ExperienceLevel) {
		out.ExperienceLevel = in.ExperienceLevel
	}
	seen := map[string]bool{}
	for _, l := range in.Languages {
		name := clip(l.Language, 60)
		key := strings.ToLower(name)
		if name == "" || seen[key] || !slices.Contains([]string{"native", "fluent", "A1", "A2", "B1", "B2", "C1", "C2"}, l.Proficiency) {
			continue
		}
		seen[key] = true
		out.Languages = append(out.Languages, candidates.Language{Language: name, Proficiency: l.Proficiency})
	}
	for _, w := range in.WorkExperience {
		job := candidates.WorkExperience{
			Company: clip(w.Company, 160), Position: clip(w.Position, 160), EmploymentType: w.EmploymentType,
			IsCurrent: w.IsCurrent, Description: clip(w.Description, 3000), Achievements: clip(w.Achievements, 3000),
			Skills: clipList(w.Skills, 20, 60),
		}
		if !slices.Contains([]string{"full_time", "part_time", "contract", "temporary", "internship"}, job.EmploymentType) {
			job.EmploymentType = "full_time"
		}
		start, startOK := month(w.Start, now)
		end, endOK := month(w.End, now)
		if job.Company == "" || job.Position == "" || !startOK || (!job.IsCurrent && (!endOK || end.Before(start))) || len(out.WorkExperience) >= 15 {
			out.Skipped++
			continue
		}
		job.StartDate = start.Format("2006-01-02")
		if !job.IsCurrent {
			job.EndDate = end.Format("2006-01-02")
		}
		out.WorkExperience = append(out.WorkExperience, job)
	}
	// The model often miscounts; the dates of the jobs give the real total.
	if years, ok := workYears(out.WorkExperience, now); ok {
		out.YearsExperience = &years
		if out.ExperienceLevel != "internship" && out.ExperienceLevel != "lead" {
			switch {
			case years < 2:
				out.ExperienceLevel = "junior"
			case years < 5:
				out.ExperienceLevel = "middle"
			default:
				out.ExperienceLevel = "senior"
			}
		}
	}
	for _, e := range in.Education {
		ed := candidates.Education{Institution: clip(e.Institution, 200), Degree: clip(e.Degree, 120), FieldOfStudy: clip(e.FieldOfStudy, 160), StartYear: e.StartYear}
		if e.GraduationYear > 0 {
			year := e.GraduationYear
			ed.GraduationYear = &year
		}
		if ed.Institution == "" || ed.Degree == "" || ed.FieldOfStudy == "" || ed.StartYear < 1900 || ed.StartYear > 2100 ||
			(ed.GraduationYear != nil && (*ed.GraduationYear < ed.StartYear || *ed.GraduationYear > 2100)) || len(out.Education) >= 10 {
			out.Skipped++
			continue
		}
		out.Education = append(out.Education, ed)
	}
	for _, link := range in.Links {
		link = strings.TrimSpace(link)
		if link != "" && !strings.Contains(link, "://") {
			link = "https://" + link
		}
		u, err := url.Parse(link)
		if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || len(link) > 300 {
			continue
		}
		host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
		switch {
		case host == "github.com" && out.GitHub == "":
			out.GitHub = link
		case strings.HasSuffix(host, "linkedin.com") && out.LinkedIn == "":
			out.LinkedIn = link
		case (host == "behance.net" || host == "dribbble.com" || strings.HasSuffix(host, "github.io")) && out.Portfolio == "":
			out.Portfolio = link
		case out.Website == "" && host != "github.com" && !strings.HasSuffix(host, "linkedin.com"):
			out.Website = link
		}
	}
	return out
}

// month reads YYYY-MM (or YYYY) as the first day of that month, not in the future.
func month(value string, now time.Time) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if len(value) == 4 {
		value += "-01"
	}
	t, err := time.Parse("2006-01", value)
	if err != nil || t.Year() < 1950 || t.After(now) {
		return time.Time{}, false
	}
	return t, true
}

// workYears adds up the months covered by the jobs, counting overlaps once.
func workYears(jobs []candidates.WorkExperience, now time.Time) (float64, bool) {
	months := map[int]bool{}
	for _, job := range jobs {
		start, err := time.Parse("2006-01-02", job.StartDate)
		if err != nil {
			continue
		}
		end := now
		if !job.IsCurrent {
			if end, err = time.Parse("2006-01-02", job.EndDate); err != nil {
				continue
			}
		}
		for m := start; !m.After(end); m = m.AddDate(0, 1, 0) {
			months[m.Year()*12+int(m.Month())] = true
		}
	}
	if len(months) == 0 {
		return 0, false
	}
	return float64(int(float64(len(months))/12*10+0.5)) / 10, true
}
