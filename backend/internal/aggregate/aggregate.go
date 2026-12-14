// Command aggregate collects vacancies from every configured source (hh.kz,
// company career sites, ATS boards, public Telegram channels), stores them and
// then hides cross-source duplicates so each vacancy is listed once.
//
//	go run ./cmd/aggregate --config config/sources.example.json --dry-run
//	go run ./cmd/aggregate --config config/sources.json --ingest
//	go run ./cmd/aggregate --dedupe-only
//
// Package aggregate collects vacancies from every configured source, stores
// them and hides duplicates. It backs cmd/aggregate and the API scheduler.
package aggregate

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"jobhub-ai/backend/internal/database"
	"jobhub-ai/backend/internal/ingestion"
	"jobhub-ai/backend/internal/jobs"
	"jobhub-ai/backend/internal/providers"
	"jobhub-ai/backend/internal/providers/greenhouse"
	"jobhub-ai/backend/internal/providers/hh"
	"jobhub-ai/backend/internal/providers/jsonld"
	"jobhub-ai/backend/internal/providers/lever"
	"jobhub-ai/backend/internal/providers/smartrecruiters"
	"jobhub-ai/backend/internal/providers/staticcareers"
	"jobhub-ai/backend/internal/providers/tgweb"
)

type Config struct {
	HH *struct {
		Enabled     bool     `json:"enabled"`
		Queries     []string `json:"queries"`
		MaxPages    int      `json:"max_pages"`
		MaxRequests int      `json:"max_requests"`
		PeriodDays  int      `json:"period_days"`
	} `json:"hh"`
	Greenhouse      []Board         `json:"greenhouse"`
	Lever           []Board         `json:"lever"`
	SmartRecruiters []Board         `json:"smartrecruiters"`
	Careers         []jsonld.Config `json:"careers"`
	// StaticCareers are company sites without JobPosting markup, read by a per-site parser.
	StaticCareers []struct {
		Slug         string `json:"slug"`
		Company      string `json:"company"`
		ListingURL   string `json:"listing_url"`
		DetailPrefix string `json:"detail_prefix"`
		Mode         string `json:"mode"`
		MaxRequests  int    `json:"max_requests"`
	} `json:"static_careers"`
	Telegram []struct {
		Channel  string `json:"channel"`
		Title    string `json:"title"`
		MaxPages int    `json:"max_pages"`
		// City is used for posts that name no city (e.g. "almaty").
		City string `json:"city,omitempty"`
	} `json:"telegram_channels"`
}

type Board struct {
	Company     string `json:"company"`
	DisplayName string `json:"display_name"`
	// KazakhstanOnly keeps postings located in Kazakhstan (global boards).
	KazakhstanOnly bool `json:"kazakhstan_only"`
	// Country is an ISO code SmartRecruiters filters on server-side, e.g. "kz".
	Country string `json:"country,omitempty"`
}

// kzOnly wraps a provider and drops postings outside Kazakhstan.
type kzOnly struct{ providers.VacancyProvider }

func (k kzOnly) Collect(ctx context.Context) (providers.Result, error) {
	res, err := k.VacancyProvider.Collect(ctx)
	kept := res.Items[:0]
	for _, it := range res.Items {
		loc := strings.ToLower(it.LocationRaw)
		if it.CanonicalCityID != "" || strings.Contains(loc, "kazakhstan") || strings.Contains(loc, "казахстан") || strings.Contains(loc, "қазақстан") {
			kept = append(kept, it)
		} else {
			res.Skipped++
		}
	}
	res.Items = kept
	return res, err
}

func wrap(p providers.VacancyProvider, kazakhstanOnly bool) providers.VacancyProvider {
	if kazakhstanOnly {
		return kzOnly{p}
	}
	return p
}

// source is a provider plus how it is registered in jobhub.job_sources.
type source struct {
	provider providers.VacancyProvider
	kind     string
	display  string
	freshFor time.Duration
}

func Run(args []string, out io.Writer, getenv func(string) string) error {
	flags := flag.NewFlagSet("aggregate", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("config", "", "sources config JSON")
	dry := flags.Bool("dry-run", false, "collect and print, no database")
	ingest := flags.Bool("ingest", false, "collect, store and dedupe")
	dedupeOnly := flags.Bool("dedupe-only", false, "only recompute duplicates")
	only := flags.String("only", "", "comma-separated source prefixes, e.g. hh,tgweb")
	sample := flags.Int("sample", 3, "sample rows per source in dry-run, 0–10")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return errors.New("usage: aggregate (--dry-run|--ingest) --config <file> [--only hh,tgweb] | --dedupe-only")
	}
	modes := 0
	for _, m := range []bool{*dry, *ingest, *dedupeOnly} {
		if m {
			modes++
		}
	}
	if modes != 1 || (!*dedupeOnly && *path == "") {
		return errors.New("choose exactly one of --dry-run, --ingest, --dedupe-only; collection needs --config")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")

	var store *jobs.PostgresStore
	if !*dry {
		url := getenv("DATABASE_URL")
		if url == "" {
			return errors.New("DATABASE_URL is required")
		}
		mode := getenv("PGX_QUERY_EXEC_MODE")
		if mode == "" {
			mode = "cache_statement"
		}
		pool, err := database.Connect(ctx, url, mode)
		if err != nil {
			return errors.New("cannot connect to database")
		}
		defer pool.Close()
		store = jobs.NewPostgresStore(pool)
		if *dedupeOnly {
			stats, err := store.ReconcileDuplicates(ctx)
			if err != nil {
				return errors.New("dedupe failed")
			}
			return enc.Encode(map[string]any{"dedupe": stats})
		}
		result, err := Ingest(ctx, pool, *path, *only, getenv, logger)
		if err != nil {
			return err
		}
		return enc.Encode(result)
	}

	sources, err := load(*path, getenv)
	if err != nil {
		return err
	}
	reports := []map[string]any{}
	svc := ingestion.NewService(nil, nil, logger, time.Hour)
	for _, s := range filter(sources, *only) {
		report, err := svc.Run(ctx, s.provider, ingestion.RunOptions{DryRun: true, Sample: max(0, min(*sample, 10))})
		entry := map[string]any{"source": s.provider.Source(), "fetched": report.Stats.FetchedCount, "valid": len(report.ValidatedIDs), "malformed": report.Malformed, "requests": report.Stats.RequestCount, "samples": report.Samples}
		if err != nil {
			entry["error"] = providers.Category(err)
		}
		reports = append(reports, entry)
	}
	return enc.Encode(map[string]any{"dry_run": true, "sources": reports})
}

// Ingest collects every configured source (or those matching only), stores the
// vacancies and recomputes duplicates.
func Ingest(ctx context.Context, pool *pgxpool.Pool, path, only string, getenv func(string) string, logger *slog.Logger) (map[string]any, error) {
	sources, err := load(path, getenv)
	if err != nil {
		return nil, err
	}
	store := jobs.NewPostgresStore(pool)
	reports := []map[string]any{}
	for _, s := range filter(sources, only) {
		if err := register(ctx, pool, s); err != nil {
			reports = append(reports, map[string]any{"source": s.provider.Source(), "error": "SOURCE_REGISTRATION_FAILED"})
			continue
		}
		svc := ingestion.NewService(store, nil, logger, s.freshFor)
		report, err := svc.Run(ctx, s.provider, ingestion.RunOptions{})
		entry := map[string]any{"source": s.provider.Source(), "stats": report.Stats, "malformed": report.Malformed, "complete": report.CompleteSnapshot}
		if err != nil {
			entry["error"] = providers.Category(err)
		}
		reports = append(reports, entry)
	}
	stats, err := store.ReconcileDuplicates(ctx)
	result := map[string]any{"sources": reports, "dedupe": stats}
	if err != nil {
		result["dedupe_error"] = "DEDUPE_FAILED"
	}
	return result, nil
}

func load(path string, getenv func(string) string) ([]source, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read config")
	}
	var cfg Config
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("invalid config JSON: %v", err)
	}
	client := &http.Client{Timeout: 25 * time.Second}
	out := []source{}
	if cfg.HH != nil && cfg.HH.Enabled {
		c := hh.NewClient(hh.Config{Queries: cfg.HH.Queries, MaxPages: cfg.HH.MaxPages, MaxRequests: cfg.HH.MaxRequests, PeriodDays: cfg.HH.PeriodDays, UserAgent: getenv("HH_USER_AGENT"), AccessToken: getenv("HH_ACCESS_TOKEN")}, client)
		out = append(out, source{c, "hh", "hh.kz", 3 * 24 * time.Hour})
	}
	for _, b := range cfg.Greenhouse {
		budget, err := greenhouse.NewImportBudget(2, 5000)
		if err != nil {
			return nil, err
		}
		p, err := greenhouse.NewClient(b.Company, budget, client)
		if err != nil {
			return nil, fmt.Errorf("greenhouse %q: invalid board", b.Company)
		}
		out = append(out, source{wrap(p, b.KazakhstanOnly), "greenhouse", b.DisplayName, 7 * 24 * time.Hour})
	}
	for _, b := range cfg.Lever {
		out = append(out, source{wrap(lever.NewClient(b.Company, b.DisplayName, client), b.KazakhstanOnly), "lever", b.DisplayName, 7 * 24 * time.Hour})
	}
	for _, b := range cfg.SmartRecruiters {
		out = append(out, source{wrap(smartrecruiters.NewClient(b.Company, b.DisplayName, client).WithCountry(b.Country), b.KazakhstanOnly), "smartrecruiters", b.DisplayName, 7 * 24 * time.Hour})
	}
	for _, c := range cfg.Careers {
		p, err := jsonld.NewClient(c, client)
		if err != nil {
			return nil, fmt.Errorf("careers %q: invalid config", c.Slug)
		}
		out = append(out, source{wrap(p, c.KazakhstanOnly), "careers", c.Company, 7 * 24 * time.Hour})
	}
	for _, c := range cfg.StaticCareers {
		p, err := staticcareers.New(staticcareers.Config{Source: "careers:" + c.Slug, Company: c.Company, ListingURL: c.ListingURL, DetailPrefix: c.DetailPrefix, LocationMode: c.Mode}, c.MaxRequests, 200, client)
		if err != nil {
			return nil, fmt.Errorf("static career site %q: invalid config", c.Slug)
		}
		out = append(out, source{p, "careers", c.Company, 7 * 24 * time.Hour})
	}
	for _, t := range cfg.Telegram {
		p, err := tgweb.NewClient(t.Channel, t.Title, t.MaxPages, client)
		if err != nil {
			return nil, fmt.Errorf("telegram channel %q: invalid name", t.Channel)
		}
		p.WithDefaultCity(t.City)
		title := t.Title
		if title == "" {
			title = "@" + t.Channel
		}
		out = append(out, source{p, "tgweb", "Telegram · " + title, 14 * 24 * time.Hour})
	}
	return out, nil
}

func filter(sources []source, only string) []source {
	if only == "" {
		return sources
	}
	out := []source{}
	for _, s := range sources {
		for _, prefix := range strings.Split(only, ",") {
			if prefix = strings.TrimSpace(prefix); prefix != "" && strings.HasPrefix(s.provider.Source(), prefix) {
				out = append(out, s)
				break
			}
		}
	}
	return out
}

// register makes sure the source exists in jobhub.job_sources. New sources are
// enabled; production visibility still needs production_permissions_confirmed.
func register(ctx context.Context, pool *pgxpool.Pool, s source) error {
	_, err := pool.Exec(ctx, `INSERT INTO jobhub.job_sources (source, provider, market, display_name, enabled, attribution_text)
		VALUES ($1, $2, 'KZ', $3, true, $4)
		ON CONFLICT (source) DO UPDATE SET display_name = EXCLUDED.display_name, updated_at = now()`,
		s.provider.Source(), s.kind, s.display, "Источник: "+s.display)
	return err
}
