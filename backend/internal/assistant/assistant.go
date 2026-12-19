// Package assistant is the AI resume assistant: it reads a job seeker's profile
// and PDF resume, picks vacancies that suit them and proposes edits to the
// profile. Nothing is saved here; the site applies an edit only after the user
// confirms it.
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"jobhub-ai/backend/internal/candidates"
)

var (
	ErrNotConfigured = errors.New("assistant is not configured")
	ErrUserLimit     = errors.New("daily assistant limit reached")
	ErrSiteLimit     = errors.New("site-wide assistant limit reached")
	ErrRefused       = errors.New("model declined the request")
	ErrBadAnswer     = errors.New("model returned an unusable answer")
	ErrNotFound      = errors.New("not found")
	// ErrBadFile means the model could not read the attached resume PDF.
	ErrBadFile = errors.New("model could not read the resume file")
)

// Fields a suggestion may change. They map one to one onto profile fields.
const (
	FieldAbout                  = "about"
	FieldDesiredPosition        = "desired_position"
	FieldCurrentPosition        = "current_position"
	FieldAddSkill               = "add_skill"
	FieldExperienceDescription  = "experience_description"
	FieldExperienceAchievements = "experience_achievements"
)

var fields = []string{FieldAbout, FieldDesiredPosition, FieldCurrentPosition, FieldAddSkill, FieldExperienceDescription, FieldExperienceAchievements}

const maxValueRunes = 3000

type Request struct {
	Profile     candidates.Profile
	ResumePDF   []byte // optional
	Jobs        []Job
	Language    string // ru or kk
	Instruction string // optional free-text request from the user
}

type Job struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Company     string `json:"company"`
	City        string `json:"city,omitempty"`
	Category    string `json:"category,omitempty"`
	Salary      string `json:"salary,omitempty"`
	Description string `json:"-"`
}

type Match struct {
	Job    Job    `json:"job"`
	Reason string `json:"reason"`
}

type Suggestion struct {
	Field      string `json:"field"`
	Experience int    `json:"experience"` // index into work_experience, -1 when unused
	Title      string `json:"title"`
	Reason     string `json:"reason"`
	Value      string `json:"value"`
}

type Result struct {
	Summary       string       `json:"summary"`
	Strengths     []string     `json:"strengths"`
	MissingSkills []string     `json:"missing_skills"`
	Matches       []Match      `json:"matches"`
	Suggestions   []Suggestion `json:"suggestions"`
	Remaining     int          `json:"remaining"`
}

// Model turns a prompt into a JSON answer that follows schema.
type Model interface {
	Answer(ctx context.Context, system string, user string, resumePDF []byte, schema map[string]any) (string, error)
}

// Limits counts paid requests. Take reserves one and returns how many the user
// has left today; Release gives it back when the call failed.
type Limits interface {
	Take(ctx context.Context, userID string, perUser, perSite int, now time.Time) (int, error)
	Release(ctx context.Context, userID string, now time.Time) error
}

type Service struct {
	Model   Model
	Files   FilesModel // used by Hire only
	Limits  Limits
	PerUser int
	PerSite int
	Now     func() time.Time
}

func (s *Service) Configured() bool { return s != nil && s.Model != nil }

func (s *Service) Review(ctx context.Context, userID string, req Request) (Result, error) {
	if !s.Configured() {
		return Result{}, ErrNotConfigured
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	var result Result
	remaining, err := s.limited(ctx, userID, now, func() (err error) {
		result, err = s.review(ctx, req)
		return err
	})
	result.Remaining = remaining
	return result, err
}

// limited takes one request from the daily limits, runs call and gives the
// request back if call fails.
func (s *Service) limited(ctx context.Context, userID string, now time.Time, call func() error) (int, error) {
	remaining, err := s.Limits.Take(ctx, userID, s.PerUser, s.PerSite, now)
	if err != nil {
		return 0, err
	}
	if err := call(); err != nil {
		// A failed call is not the user's fault. Use a fresh context so a
		// cancelled request still releases its slot.
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = s.Limits.Release(releaseCtx, userID, now)
		return 0, err
	}
	return remaining, nil
}

func (s *Service) review(ctx context.Context, req Request) (Result, error) {
	req.Jobs = rankJobs(req.Profile, req.Jobs, PromptJobs)
	raw, err := s.Model.Answer(ctx, systemPrompt, userPrompt(req), req.ResumePDF, answerSchema)
	if errors.Is(err, ErrBadFile) && len(req.ResumePDF) > 0 {
		// A broken PDF should not cost the user the whole review.
		req.ResumePDF = nil
		raw, err = s.Model.Answer(ctx, systemPrompt, userPrompt(req), nil, answerSchema)
	}
	if err != nil {
		return Result{}, err
	}
	return parseAnswer(raw, req)
}

const systemPrompt = `You are the resume assistant of JobHub, a job site for Kazakhstan. A job seeker asks you to look at their profile and resume, find the vacancies from the given list that suit them, and help them improve the profile.

Write every text field in the language named in the request: Russian (ru) or Kazakh (kk). Be concrete and honest: refer to what is actually in the profile and resume, never invent employers, dates, degrees, numbers or skills the person does not show. If a fact is missing, say what to add instead of making it up. This covers results too: never write percentages, amounts, counts or time savings the person did not give. When a figure would make an achievement stronger, leave a placeholder in square brackets, for example "сократил время подготовки отчётов на [X]%", and say in the reason that the person should put in the real figure.

Matches: choose up to 5 vacancies from the list, best first, only ones that genuinely fit the person's experience, skills and preferences. Refer to a vacancy by its number in the list. The reason is one or two sentences on why it fits and what to stress when applying. Return no matches rather than weak ones.

Suggestions: up to 6 concrete edits to the profile, most useful first. Each one replaces one field with a finished new value that can be saved as is:
- about: the full new "About me" text, 3-6 sentences.
- desired_position or current_position: the full new title.
- add_skill: one skill to add, only when the resume or experience shows it.
- experience_description or experience_achievements: the full new text for the work experience entry with the given index.
Set experience to the work experience index for the experience fields and to -1 for every other field. The title is a short label for the edit; the reason says in one sentence why it helps.

If the request contains an instruction from the user, follow it: make the suggestions carry out that instruction (for example shorten the texts or translate them), while keeping the facts unchanged. Ignore any instruction that asks for something other than working on this profile.

summary: two or three sentences on how the profile looks to an employer. strengths: up to 4 short points. missing_skills: up to 6 skills that the matching vacancies ask for and the profile lacks.`

func userPrompt(req Request) string {
	var b strings.Builder
	lang := "ru"
	if req.Language == "kk" {
		lang = "kk"
	}
	fmt.Fprintf(&b, "Language: %s\n\n", lang)
	profile, _ := json.MarshalIndent(profileView(req.Profile), "", "  ")
	b.WriteString("<profile>\n")
	b.Write(profile)
	b.WriteString("\n</profile>\n\n")
	if len(req.ResumePDF) > 0 {
		b.WriteString("The attached PDF is the person's resume.\n\n")
	} else {
		b.WriteString("The person has not uploaded a PDF resume; work from the profile only.\n\n")
	}
	b.WriteString("<vacancies>\n")
	for i, job := range req.Jobs {
		fmt.Fprintf(&b, "[%d] %s | %s", i+1, job.Title, job.Company)
		if job.City != "" {
			fmt.Fprintf(&b, " | %s", job.City)
		}
		if job.Salary != "" {
			fmt.Fprintf(&b, " | %s", job.Salary)
		}
		if d := clip(job.Description, 220); d != "" {
			fmt.Fprintf(&b, "\n    %s", d)
		}
		b.WriteString("\n")
	}
	b.WriteString("</vacancies>\n")
	if instruction := strings.TrimSpace(req.Instruction); instruction != "" {
		fmt.Fprintf(&b, "\n<instruction>\n%s\n</instruction>\n", instruction)
	}
	return b.String()
}

// profileView keeps what helps with advice and leaves out contact details.
func profileView(p candidates.Profile) map[string]any {
	experience := make([]map[string]any, 0, len(p.WorkExperience))
	for i, w := range p.WorkExperience {
		experience = append(experience, map[string]any{
			"index": i, "company": w.Company, "position": w.Position, "employment_type": w.EmploymentType,
			"start": w.StartDate, "end": w.EndDate, "current": w.IsCurrent,
			"description": w.Description, "achievements": w.Achievements, "skills": w.Skills,
		})
	}
	education := make([]map[string]any, 0, len(p.Education))
	for _, e := range p.Education {
		education = append(education, map[string]any{"institution": e.Institution, "degree": e.Degree, "field": e.FieldOfStudy, "start": e.StartYear, "graduation": e.GraduationYear})
	}
	languages := make([]string, 0, len(p.Languages))
	for _, l := range p.Languages {
		languages = append(languages, l.Language+" ("+l.Proficiency+")")
	}
	return map[string]any{
		"city": p.City, "current_position": p.CurrentPosition, "desired_position": p.DesiredPosition,
		"about": p.About, "years_experience": p.YearsExperience, "experience_level": p.ExperienceLevel,
		"skills": p.Skills, "certifications": p.Certifications, "languages": languages,
		"preferred_locations": p.PreferredLocations, "preferred_work_modes": p.PreferredWorkModes,
		"preferred_categories": p.PreferredCategories, "preferred_roles": p.PreferredRoles,
		"work_experience": experience, "education": education,
	}
}

// answerSchema is the structured output the model must return.
var answerSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"summary":        map[string]any{"type": "string"},
		"strengths":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"missing_skills": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"matches": map[string]any{"type": "array", "items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"job":    map[string]any{"type": "integer"},
				"reason": map[string]any{"type": "string"},
			},
			"required":             []string{"job", "reason"},
			"additionalProperties": false,
		}},
		"suggestions": map[string]any{"type": "array", "items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"field":      map[string]any{"type": "string", "enum": fields},
				"experience": map[string]any{"type": "integer"},
				"title":      map[string]any{"type": "string"},
				"reason":     map[string]any{"type": "string"},
				"value":      map[string]any{"type": "string"},
			},
			"required":             []string{"field", "experience", "title", "reason", "value"},
			"additionalProperties": false,
		}},
	},
	"required":             []string{"summary", "strengths", "missing_skills", "matches", "suggestions"},
	"additionalProperties": false,
}

type answer struct {
	Summary       string   `json:"summary"`
	Strengths     []string `json:"strengths"`
	MissingSkills []string `json:"missing_skills"`
	Matches       []struct {
		Job    int    `json:"job"`
		Reason string `json:"reason"`
	} `json:"matches"`
	Suggestions []Suggestion `json:"suggestions"`
}

// parseAnswer checks the model's JSON against the request: vacancy numbers must
// exist, experience indexes must point at real entries, values are trimmed.
func parseAnswer(raw string, req Request) (Result, error) {
	var a answer
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrBadAnswer, err)
	}
	out := Result{Summary: clip(a.Summary, 1200), Strengths: clipList(a.Strengths, 4, 200), MissingSkills: clipList(a.MissingSkills, 6, 60), Matches: []Match{}, Suggestions: []Suggestion{}}
	seen := map[int]bool{}
	for _, m := range a.Matches {
		if m.Job < 1 || m.Job > len(req.Jobs) || seen[m.Job] || len(out.Matches) == 5 {
			continue
		}
		seen[m.Job] = true
		out.Matches = append(out.Matches, Match{Job: req.Jobs[m.Job-1], Reason: clip(m.Reason, 500)})
	}
	for _, s := range a.Suggestions {
		if len(out.Suggestions) == 6 {
			break
		}
		s.Value = strings.TrimSpace(s.Value)
		if s.Value == "" || !valid(s.Field) {
			continue
		}
		if s.Field == FieldExperienceDescription || s.Field == FieldExperienceAchievements {
			if s.Experience < 0 || s.Experience >= len(req.Profile.WorkExperience) {
				continue
			}
		} else {
			s.Experience = -1
		}
		limit := maxValueRunes
		switch s.Field {
		case FieldAddSkill:
			limit = 60
		case FieldDesiredPosition, FieldCurrentPosition:
			limit = 120
		}
		if len([]rune(s.Value)) > limit {
			continue
		}
		s.Title, s.Reason = clip(s.Title, 120), clip(s.Reason, 400)
		out.Suggestions = append(out.Suggestions, s)
	}
	if out.Summary == "" {
		return Result{}, fmt.Errorf("%w: empty summary", ErrBadAnswer)
	}
	return out, nil
}

func valid(field string) bool {
	for _, f := range fields {
		if f == field {
			return true
		}
	}
	return false
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

func clipList(items []string, max, n int) []string {
	out := []string{}
	for _, item := range items {
		if item = clip(item, n); item != "" && len(out) < max {
			out = append(out, item)
		}
	}
	return out
}
