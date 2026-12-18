package turnstile

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("secret") != "s" || r.Form.Get("remoteip") != "1.2.3.4" {
			t.Errorf("form = %v", r.Form)
		}
		if r.Form.Get("response") == "good" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
	}))
	defer srv.Close()
	c := New("site", "s", srv.URL)
	if ok, err := c.Verify(t.Context(), "good", "1.2.3.4"); !ok || err != nil {
		t.Fatalf("good: %v %v", ok, err)
	}
	if ok, _ := c.Verify(t.Context(), "bad", "1.2.3.4"); ok {
		t.Fatal("bad token passed")
	}
	if ok, _ := c.Verify(t.Context(), "", "1.2.3.4"); ok {
		t.Fatal("empty token passed")
	}
}
