package growth

import "testing"

func TestEmailMatchesWebsite(t *testing.T) {
	for _, tc := range []struct {
		email, site string
		want        bool
	}{
		{"hr@kaspi.kz", "https://kaspi.kz", true},
		{"hr@kaspi.kz", "https://www.kaspi.kz/career", true},
		{"hr@corp.kaspi.kz", "kaspi.kz", true},
		{"hr@gmail.com", "https://kaspi.kz", false},
		{"hr@notkaspi.kz", "https://kaspi.kz", false},
		{"hr@kaspi.kz", "", false},
		{"bad", "https://kaspi.kz", false},
		{"hr@co.kz", "https://kaspi.co.kz", false},
		{"hr@kz", "https://kaspi.kz", false},
	} {
		if got := EmailMatchesWebsite(tc.email, tc.site); got != tc.want {
			t.Errorf("%s %s: %v", tc.email, tc.site, got)
		}
	}
}
