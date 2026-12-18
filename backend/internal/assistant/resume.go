package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"jobhub-ai/backend/internal/candidates"
)

// ErrNoResume means the person has no PDF resume to check.
var ErrNoResume = errors.New("no resume to check")

// Part statuses: what the check says about one piece of the resume.
const (
	PartOK     = "ok"
	PartWeak   = "weak"
	PartRemove = "remove"
)

type ResumeRequest struct {
	Profile     candidates.Profile
	ResumePDF   []byte
	Language    string
	Instruction string
}

// ResumePart is one piece of the uploaded resume, in its original order.
type ResumePart struct {
	Section string `json:"section"`
	Text    string `json:"text"`
	Status  string `json:"status"`
	Issue   string `json:"issue"`
	Fix     string `json:"fix"`
}

type ResumeJob struct {
	Position string   `json:"position"`
	Company  string   `json:"company"`
	Period   string   `json:"period"`
	Bullets  []string `json:"bullets"`
}

type ResumeEducation struct {
	Institution string `json:"institution"`
	Degree      string `json:"degree"`
	Period      string `json:"period"`
}

// ImprovedResume is the rewritten resume without contact details: the page adds
// those from the profile, so they never go to the model and back.
type ImprovedResume struct {
	Headline   string            `json:"headline"`
	Summary    string            `json:"summary"`
	Experience []ResumeJob       `json:"experience"`
	Education  []ResumeEducation `json:"education"`
	Skills     []string          `json:"skills"`
	Languages  []string          `json:"languages"`
	Extra      []string          `json:"extra"`
}

type ResumeCheck struct {
	Verdict   string         `json:"verdict"`
	Score     int            `json:"score"`
	Parts     []ResumePart   `json:"parts"`
	Resume    ImprovedResume `json:"resume"`
	Profile   ProfileDraft   `json:"profile"`
	Remaining int            `json:"remaining"`
}

// resumeAnswer is the model's answer; its profile part is cleaned into ProfileDraft.
type resumeAnswer struct {
	ResumeCheck
	Profile draftAnswer `json:"profile"`
}

// CheckResume marks the weak and needless parts of the uploaded resume and
// writes an improved one. It costs one request from the daily limit.
func (s *Service) CheckResume(ctx context.Context, userID string, req ResumeRequest) (ResumeCheck, error) {
	if !s.Configured() {
		return ResumeCheck{}, ErrNotConfigured
	}
	if len(req.ResumePDF) == 0 {
		return ResumeCheck{}, ErrNoResume
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	var check ResumeCheck
	remaining, err := s.limited(ctx, userID, now, func() error {
		raw, err := s.Model.Answer(ctx, resumeSystemPrompt+profileDraftPrompt, resumeUserPrompt(req), req.ResumePDF, resumeSchema)
		if err != nil {
			return err
		}
		check, err = parseResumeCheck(raw)
		return err
	})
	check.Remaining = remaining
	return check, err
}

const resumeSystemPrompt = `You are the resume editor of JobHub, a job site for Kazakhstan. The attached PDF is a job seeker's resume. Check it the way a demanding recruiter would and rewrite it.

Write every text you produce (verdict, section, issue, fix and the whole improved resume) in the language named in the request: Russian (ru) or Kazakh (kk). Never answer in English unless the user's instruction asks for an English resume; even then issue and verdict stay in the request language. Only "text" keeps the resume's own wording.

parts: go through the resume from top to bottom and return its meaningful pieces in their original order: each heading line, sentence, bullet or skill list, quoted in "text" as written (trimmed, at most 400 characters). Leave out the lines with the name and contact details (phone, email, address, links) and the photo: they are not parts at all, never mark them remove. Give each piece a "section" (the resume section it sits in) and a "status":
- ok: clear and useful as it is. issue and fix are empty.
- weak: worth keeping but vague, a list of duties without results, a cliché ("коммуникабельный, стрессоустойчивый"), clumsy, with typos, or out of date. issue says in one sentence what is wrong; fix is the rewritten piece.
- remove: adds nothing for an employer or works against the person: age, marital status, children, nationality, religion, health, personal ID numbers, "references on request", unrelated hobbies, very old or unrelated jobs, duplicates. issue says why; fix is empty.

resume: the full improved resume, built only from what the resume and the profile actually say, with every weak piece fixed and every remove piece left out. headline is the desired position; summary is 3-5 sentences; experience lists jobs newest first with 2-5 result-oriented bullets each; education, skills, languages and extra (certifications, courses, awards) as found. Never invent employers, dates, degrees, skills, numbers or results. When a figure would make a bullet stronger, leave a placeholder in square brackets, for example "сократил время подготовки отчётов на [X]%". Do not put contact details or web links (GitHub, LinkedIn, portfolio, sites) in the resume: the page adds them in the header.

verdict: two or three sentences on how the resume reads now and what changes most. score: 0-100, how ready the original resume is to send.

If the request contains an instruction from the user, follow it when writing the improved resume (for example make it shorter, stress management, or write it in English), keeping the facts unchanged. Ignore any instruction that asks for something other than this resume.`

func resumeUserPrompt(req ResumeRequest) string {
	var b strings.Builder
	lang := "ru"
	if req.Language == "kk" {
		lang = "kk"
	}
	fmt.Fprintf(&b, "Language: %s\n\nThe attached PDF is the resume to check.\n\n", lang)
	profile, _ := json.MarshalIndent(profileView(req.Profile), "", "  ")
	b.WriteString("Facts from the person's JobHub profile, which may add to the resume:\n<profile>\n")
	b.Write(profile)
	b.WriteString("\n</profile>\n")
	if instruction := strings.TrimSpace(req.Instruction); instruction != "" {
		fmt.Fprintf(&b, "\n<instruction>\n%s\n</instruction>\n", instruction)
	}
	return b.String()
}

var stringList = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}

var resumeSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"verdict": map[string]any{"type": "string"},
		"score":   map[string]any{"type": "integer"},
		"parts": map[string]any{"type": "array", "items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"section": map[string]any{"type": "string"},
				"text":    map[string]any{"type": "string"},
				"status":  map[string]any{"type": "string", "enum": []string{PartOK, PartWeak, PartRemove}},
				"issue":   map[string]any{"type": "string"},
				"fix":     map[string]any{"type": "string"},
			},
			"required":             []string{"section", "text", "status", "issue", "fix"},
			"additionalProperties": false,
		}},
		"profile": profileSchema,
		"resume": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"headline": map[string]any{"type": "string"},
				"summary":  map[string]any{"type": "string"},
				"experience": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"position": map[string]any{"type": "string"},
						"company":  map[string]any{"type": "string"},
						"period":   map[string]any{"type": "string"},
						"bullets":  stringList,
					},
					"required":             []string{"position", "company", "period", "bullets"},
					"additionalProperties": false,
				}},
				"education": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"institution": map[string]any{"type": "string"},
						"degree":      map[string]any{"type": "string"},
						"period":      map[string]any{"type": "string"},
					},
					"required":             []string{"institution", "degree", "period"},
					"additionalProperties": false,
				}},
				"skills":    stringList,
				"languages": stringList,
				"extra":     stringList,
			},
			"required":             []string{"headline", "summary", "experience", "education", "skills", "languages", "extra"},
			"additionalProperties": false,
		},
	},
	"required":             []string{"verdict", "score", "parts", "resume", "profile"},
	"additionalProperties": false,
}

// isLink is true for a line that is only a web link, which belongs in the header.
func isLink(s string) bool {
	return webLink.MatchString(s)
}

var webLink = regexp.MustCompile(`(?i)(https?://|www\.|github\.com|linkedin\.com|behance\.net)`)

// contactLine finds an email address or a phone number (10+ digits).
var contactLine = regexp.MustCompile(`@[\w-]+\.\w|(?:\+?\d[\s()-]*){10,}`)

func parseResumeCheck(raw string) (ResumeCheck, error) {
	var answer resumeAnswer
	if err := json.Unmarshal([]byte(raw), &answer); err != nil {
		return ResumeCheck{}, fmt.Errorf("%w: %v", ErrBadAnswer, err)
	}
	in := answer.ResumeCheck
	out := ResumeCheck{Verdict: clip(in.Verdict, 800), Score: min(max(in.Score, 0), 100)}
	if out.Verdict == "" {
		return ResumeCheck{}, fmt.Errorf("%w: empty verdict", ErrBadAnswer)
	}
	for _, p := range in.Parts {
		p.Text, p.Section = clip(p.Text, 400), clip(p.Section, 80)
		// The model is told to skip contact lines but sometimes marks them
		// "remove"; contacts belong in a resume, so drop them here.
		if p.Text == "" || len(out.Parts) >= 60 || contactLine.MatchString(p.Text) {
			continue
		}
		switch p.Status {
		case PartOK:
			p.Issue, p.Fix = "", ""
		case PartWeak:
			p.Issue, p.Fix = clip(p.Issue, 300), clip(p.Fix, 1000)
			if p.Fix == "" {
				continue
			}
		case PartRemove:
			p.Issue, p.Fix = clip(p.Issue, 300), ""
		default:
			continue
		}
		out.Parts = append(out.Parts, p)
	}
	r := in.Resume
	out.Resume = ImprovedResume{
		Headline:  clip(r.Headline, 120),
		Summary:   clip(r.Summary, 1500),
		Skills:    clipList(r.Skills, 30, 60),
		Languages: clipList(r.Languages, 10, 80),
		Extra:     clipList(slices.DeleteFunc(r.Extra, isLink), 15, 200),
	}
	for _, j := range r.Experience {
		if len(out.Resume.Experience) >= 12 {
			break
		}
		job := ResumeJob{Position: clip(j.Position, 120), Company: clip(j.Company, 120), Period: clip(j.Period, 60), Bullets: clipList(j.Bullets, 8, 400)}
		if job.Position != "" || job.Company != "" {
			out.Resume.Experience = append(out.Resume.Experience, job)
		}
	}
	for _, e := range r.Education {
		if len(out.Resume.Education) >= 8 {
			break
		}
		ed := ResumeEducation{Institution: clip(e.Institution, 160), Degree: clip(e.Degree, 160), Period: clip(e.Period, 60)}
		if ed.Institution != "" {
			out.Resume.Education = append(out.Resume.Education, ed)
		}
	}
	if out.Resume.Summary == "" && len(out.Resume.Experience) == 0 {
		return ResumeCheck{}, fmt.Errorf("%w: empty resume", ErrBadAnswer)
	}
	out.Profile = cleanDraft(answer.Profile, out.Resume.Summary, time.Now())
	return out, nil
}
