package candidates

import "testing"

func TestValidEmployerTransition(t *testing.T) {
	for _, test := range []struct {
		current, next string
		want          bool
	}{
		{"sent", "viewed", true},
		{"interview", "in_review", true},
		{"rejected", "interview", true},
		{"offer", "rejected", true},
		{"withdrawn", "viewed", false},
		{"viewed", "sent", false},
		{"viewed", "withdrawn", false},
		{"viewed", "", false},
		{"viewed", "unknown", false},
	} {
		if got := validEmployerTransition(test.current, test.next); got != test.want {
			t.Errorf("%s -> %s: got %v, want %v", test.current, test.next, got, test.want)
		}
	}
}
