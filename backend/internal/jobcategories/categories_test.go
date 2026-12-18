package jobcategories

import (
	"os"
	"regexp"
	"testing"
)

func TestMatches(t *testing.T) {
	cases := map[string]string{
		"Senior Backend Developer · Kaspi.kz":            "it",
		"Менеджер по продажам":                           "sales",
		"Бортпроводник · Air Astana":                     "aviation",
		"Ведущий инженер по безопасности и охране труда": "engineering",
	}
	for text, key := range cases {
		if !MatchesAny([]string{key}, text) {
			t.Errorf("%q should be %s", text, key)
		}
	}
	if MatchesAny([]string{"medicine"}, "Backend Developer") {
		t.Error("developer is not medicine")
	}
	if !MatchesAny(nil, "anything") {
		t.Error("no categories means every vacancy")
	}
}

func TestKeysMatchFrontend(t *testing.T) {
	data, err := os.ReadFile("../../../frontend/src/lib/jobCategories.ts")
	if err != nil {
		t.Skip("frontend not checked out")
	}
	keys := regexp.MustCompile(`\{ key: "([a-zA-Z]+)"`).FindAllStringSubmatch(string(data), -1)
	if len(keys) != len(All) {
		t.Fatalf("frontend has %d categories, backend %d", len(keys), len(All))
	}
	for i, k := range keys {
		if All[i].Key != k[1] {
			t.Errorf("category %d: frontend %s, backend %s", i, k[1], All[i].Key)
		}
	}
}
