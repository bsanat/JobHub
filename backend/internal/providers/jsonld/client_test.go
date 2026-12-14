package jsonld

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const detail = `<html><head><script type="application/ld+json">{"@context":"https://schema.org","@graph":[{"@type":"Organization","name":"Acme"},{"@type":"JobPosting","title":"Инженер-механик","identifier":{"@type":"PropertyValue","value":"ENG-7"},"description":"<p>Обслуживание оборудования на производстве.</p><ul><li>Опыт от 3 лет</li></ul>","datePosted":"2026-12-05","validThrough":"2027-01-31","employmentType":["FULL_TIME"],"hiringOrganization":{"@type":"Organization","name":"АО Acme"},"jobLocation":{"@type":"Place","address":{"@type":"PostalAddress","addressLocality":"Атырау"}},"baseSalary":{"@type":"MonetaryAmount","currency":"KZT","value":{"@type":"QuantitativeValue","minValue":500000,"maxValue":700000,"unitText":"MONTH"}}}]}</script></head></html>`

func TestCollectFollowsLinksAndRespectsRobots(t *testing.T) {
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /careers/private/\n"))
		case "/careers":
			_, _ = w.Write([]byte(`<a href="/careers/vacancy/7">Инженер</a> <a href="/careers/private/9">x</a> <a href="/about">about</a> <a href="https://other.example/careers/vacancy/1">ext</a>`))
		case "/careers/vacancy/7":
			_, _ = w.Write([]byte(detail))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := NewClient(Config{Slug: "acme", Company: "Acme", ListingURLs: []string{srv.URL + "/careers"}, LinkPattern: `^/careers/(vacancy|private)/`}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Skipped != 1 {
		t.Fatalf("items=%d skipped=%d hits=%v", len(res.Items), res.Skipped, hits)
	}
	for _, h := range hits {
		if strings.HasPrefix(h, "/careers/private") {
			t.Fatal("fetched a path disallowed by robots.txt")
		}
	}
	it := res.Items[0]
	if it.ExternalID != "ENG-7" || it.CompanyNameRaw != "АО Acme" || it.CanonicalCityID != "atyrau" || it.EmploymentType != "full_time" || it.SalaryRaw != "500000–700000 ₸" || it.ExternalExpiresAt == nil || !strings.Contains(it.Description, "• Опыт от 3 лет") {
		t.Fatalf("%+v", it)
	}
}

func TestRobotsSpecificGroup(t *testing.T) {
	r := ParseRobotsForTest("User-agent: Googlebot\nDisallow: /\n\nUser-agent: JobHubCollector\nDisallow: /jobs/\n")
	if r.Allowed("/jobs/1") || !r.Allowed("/careers") {
		t.Fatal("robots group handling")
	}
}

func TestCollectFromSitemapWithDefaultCity(t *testing.T) {
	page := strings.Replace(strings.Replace(detail, `"addressLocality":"Атырау"`, `"addressLocality":"KZ"`, 1), `"datePosted":"2026-12-05"`, `"datePosted":"2026-02-19 15:49:04.344768"`, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sitemap/vacancies.xml":
			_, _ = w.Write([]byte(`<urlset><url><loc>` + "http://" + r.Host + `/vacancy/java-dev</loc></url><url><loc>http://` + r.Host + `/about</loc></url></urlset>`))
		case "/vacancy/java-dev":
			_, _ = w.Write([]byte(page))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := NewClient(Config{Slug: "kaspi", Company: "Kaspi.kz", SitemapURLs: []string{srv.URL + "/sitemap/vacancies.xml"}, LinkPattern: `^/vacancy/[a-z0-9-]+$`, DefaultCity: "almaty"}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Collect(context.Background())
	if err != nil || len(res.Items) != 1 {
		t.Fatalf("err=%v items=%d", err, len(res.Items))
	}
	if it := res.Items[0]; it.CanonicalCityID != "almaty" || it.ExternalPublishedAt == nil {
		t.Fatalf("%+v", it)
	}
}
