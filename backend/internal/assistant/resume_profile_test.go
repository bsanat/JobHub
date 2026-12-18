package assistant

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCleanDraftKeepsOnlyValidFields(t *testing.T) {
	var in draftAnswer
	raw := `{"city":"Алматы","phone":"8 701 234 56 78","birth_date":"1995-03-12","current_position":"Аналитик",
	 "years_experience":3.46,"experience_level":"guru","skills":["SQL"],
	 "languages":[{"language":"Английский","proficiency":"B2"},{"language":"английский","proficiency":"C1"},{"language":"Казахский","proficiency":"good"}],
	 "work_experience":[
	  {"company":"ТОО Ромашка","position":"Аналитик","employment_type":"","start":"2022-03","end":"","is_current":true,"description":"","achievements":"a","skills":[]},
	  {"company":"Анар","position":"Кассир","employment_type":"part_time","start":"2013","end":"2014-05","is_current":false,"description":"","achievements":"","skills":[]},
	  {"company":"Без дат","position":"Кто-то","employment_type":"full_time","start":"","end":"","is_current":false,"description":"","achievements":"","skills":[]}],
	 "education":[{"institution":"КазНУ","degree":"Бакалавр","field_of_study":"Экономика","start_year":2013,"graduation_year":2017},
	  {"institution":"Курсы","degree":"Сертификат","field_of_study":"","start_year":0,"graduation_year":2020}],
	 "links":["github.com/asan","https://www.linkedin.com/in/asan","javascript:alert(1)","https://asan.kz"]}`
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	got := cleanDraft(in, "О себе", time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC))
	if got.CityID == "" || got.Phone != "+77012345678" || got.BirthDate != "1995-03-12" || *got.YearsExperience != 6.3 || got.ExperienceLevel != "senior" {
		t.Fatalf("scalars: %+v", got)
	}
	if len(got.Languages) != 1 || len(got.WorkExperience) != 2 || len(got.Education) != 1 || got.Skipped != 2 {
		t.Fatalf("lists: langs=%d jobs=%d edu=%d skipped=%d", len(got.Languages), len(got.WorkExperience), len(got.Education), got.Skipped)
	}
	if w := got.WorkExperience[0]; w.StartDate != "2022-03-01" || w.EndDate != "" || w.EmploymentType != "full_time" {
		t.Fatalf("current job: %+v", w)
	}
	if w := got.WorkExperience[1]; w.StartDate != "2013-01-01" || w.EndDate != "2014-05-01" {
		t.Fatalf("old job: %+v", w)
	}
	if got.GitHub != "https://github.com/asan" || got.LinkedIn == "" || got.Website != "https://asan.kz" || got.About != "О себе" {
		t.Fatalf("links: %+v", got)
	}
}
