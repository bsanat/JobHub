package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeFiles struct {
	answer string
	errs   []error
	user   string
	calls  [][][]byte
}

func (f *fakeFiles) AnswerFiles(_ context.Context, _, user string, pdfs [][]byte, _ map[string]any) (string, error) {
	f.user = user
	f.calls = append(f.calls, pdfs)
	if len(f.errs) >= len(f.calls) && f.errs[len(f.calls)-1] != nil {
		return "", f.errs[len(f.calls)-1]
	}
	return f.answer, nil
}

const hireAnswer = `{"reply":"{1} подходит лучше, чем {2}. {9} нет.","decisions":[
 {"candidate":1,"step":"interview","score":140,"reason":"React 4 года"},
 {"candidate":1,"step":"rejected","score":1,"reason":"дубль"},
 {"candidate":2,"step":"rejected","score":5,"reason":"нет данных"},
 {"candidate":7,"step":"offer","score":90,"reason":"нет такого"},
 {"candidate":3,"step":"fired","score":90,"reason":"нет такого шага"}]}`

func hireRequest() HireRequest {
	return HireRequest{Vacancy: Vacancy{Title: "Frontend"}, Language: "ru", Instruction: "Чем Асель Нурланова лучше?",
		Applicants: []Applicant{
			{ApplicationID: "a", Name: "Асель Нурланова", Status: "sent", PDF: []byte("%PDF-a")},
			{ApplicationID: "b", Name: "Данияр Омаров", Status: "viewed"},
			{ApplicationID: "c", Name: "Тимур Ахметов", Status: "viewed", PDF: []byte("%PDF-c")},
		}}
}

func TestHireKeepsValidDecisionsAndHidesNames(t *testing.T) {
	model, limits := &fakeFiles{answer: hireAnswer}, &fakeLimits{}
	s := &Service{Files: model, Limits: limits, PerUser: 3, PerSite: 10}
	got, err := s.Hire(context.Background(), "u", hireRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Decisions) != 2 || got.Decisions[0].ApplicationID != "a" || got.Decisions[0].Score != 100 {
		t.Fatalf("decisions = %+v", got.Decisions)
	}
	if d := got.Decisions[1]; d.Step != StepReserve || d.Readable {
		t.Fatalf("a person without a resume must stay in reserve: %+v", d)
	}
	if got.Reply != "Асель Нурланова подходит лучше, чем Данияр Омаров. {9} нет." || got.Remaining != 2 {
		t.Fatalf("reply = %q remaining = %d", got.Reply, got.Remaining)
	}
	if strings.Contains(model.user, "Нурланова") || !strings.Contains(model.user, "Чем {1} лучше?") || !strings.Contains(model.user, "attached PDF 2") {
		t.Fatalf("prompt = %s", model.user)
	}
}

func TestHireRetriesWithoutPDFsAndReleasesOnFailure(t *testing.T) {
	model, limits := &fakeFiles{answer: hireAnswer, errs: []error{ErrBadFile}}, &fakeLimits{}
	s := &Service{Files: model, Limits: limits, PerUser: 3, PerSite: 10}
	got, err := s.Hire(context.Background(), "u", hireRequest())
	if err != nil || len(model.calls) != 2 || len(model.calls[1]) != 0 || got.Decisions[0].Step != StepReserve {
		t.Fatalf("err = %v calls = %d decisions = %+v", err, len(model.calls), got.Decisions)
	}
	s.Files = &fakeFiles{errs: []error{ErrQuota}}
	if _, err = s.Hire(context.Background(), "u", hireRequest()); !errors.Is(err, ErrQuota) || limits.released != 1 {
		t.Fatalf("err = %v released = %d", err, limits.released)
	}
}
