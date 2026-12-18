package assistant

import (
	"strings"
	"testing"

	"jobhub-ai/backend/internal/candidates"
)

func TestRankJobsPutsClosestFirst(t *testing.T) {
	jobs := []Job{
		{ID: "1", Title: "Кассир", City: "Алматы"},
		{ID: "2", Title: "Водитель", City: "Астана"},
		{ID: "3", Title: "Продуктовый аналитик", City: "Алматы", Description: "SQL, Python, дашборды"},
		{ID: "4", Title: "Менеджер по продажам", City: "Алматы", Description: "Отчёты в Excel и Power BI"},
		{ID: "5", Title: "Аналитик данных", City: "Астана"},
	}
	profile := candidates.Profile{City: "Алматы", DesiredPosition: "Аналитик данных", Skills: []string{"SQL", "Power BI"}}
	got := rankJobs(profile, jobs, 3)
	if len(got) != 3 || got[0].ID != "5" || got[1].ID != "3" || got[2].ID != "4" {
		t.Fatalf("got %v", ids(got))
	}
}

func TestRankJobsKeepsNewestForEmptyProfile(t *testing.T) {
	jobs := []Job{{ID: "a", Title: "x"}, {ID: "b", Title: "y"}, {ID: "c", Title: "z"}}
	if got := rankJobs(candidates.Profile{}, jobs, 2); ids(got) != "ab" {
		t.Fatalf("got %v", ids(got))
	}
}

func TestReviewSendsOnlyClosestJobs(t *testing.T) {
	jobs := make([]Job, PromptJobs+25)
	for i := range jobs {
		jobs[i] = Job{ID: string(rune('a' + i%26)), Title: "Вакансия"}
	}
	model := &fakeModel{answer: `{"summary":"ok","strengths":[],"missing_skills":[],"matches":[],"suggestions":[]}`}
	s := &Service{Model: model}
	if _, err := s.review(t.Context(), Request{Jobs: jobs, Language: "ru"}); err != nil {
		t.Fatal(err)
	}
	if want := "[40] "; !strings.Contains(model.user, want) || strings.Contains(model.user, "[41] ") {
		t.Fatalf("prompt does not hold exactly %d vacancies", PromptJobs)
	}
}

func ids(jobs []Job) string {
	out := ""
	for _, j := range jobs {
		out += j.ID
	}
	return out
}
