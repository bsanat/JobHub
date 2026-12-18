import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Filter, X } from "lucide-react";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import type { JobSearchParams } from "../api/models/job";
import { repositories } from "../api/repositories";
import { JobFilters } from "../components/jobs/JobFilters";
import { JobSearchForm, type JobSearchValues } from "../components/jobs/JobSearchForm";
import { MarketplaceJobRow } from "../components/jobs/MarketplaceJobRow";
import { Button } from "../components/ui/Button";
import { EmptyState, ErrorState, JobListSkeleton } from "../components/ui/Feedback";
import { Pagination } from "../components/ui/Navigation";
import { Drawer } from "../components/ui/Overlays";
import { SiteShell } from "../layouts/SiteShell";
import { cityName, isCityId, kazakhstanCities } from "../lib/cities";
import { categoryByKey, jobCategories } from "../lib/jobCategories";
import { useSeo } from "../lib/seo";
import { AlertSubscribe } from "../components/growth/AlertSubscribe";
import { parseJobSearchParams, serializeJobSearchParams } from "../lib/jobSearchParams";

export function JobsPage() {
  const { t, i18n } = useTranslation();
  const [urlParams, setUrlParams] = useSearchParams();
  const navigate = useNavigate();
  // /vakansii/:city/:category are indexable landing pages for search engines;
  // any filter change moves the visitor to the ordinary /jobs page.
  const { city: seoCity, category: seoCategory } = useParams();
  const landingCity = isCityId(seoCity) ? seoCity : undefined;
  const landingCategory = seoCategory ? categoryByKey(seoCategory) : undefined;
  const isLanding = Boolean(seoCity);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const search = useMemo<JobSearchParams>(() => {
    const parsed = { ...parseJobSearchParams(urlParams), pageSize: 20 };
    if (!isLanding) return parsed;
    return { ...parsed, city: landingCity, query: parsed.query ?? landingCategory?.query };
  }, [urlParams, isLanding, landingCity, landingCategory]);
  const jobs = useQuery({ queryKey: ["jobs", search], queryFn: () => repositories.jobs.search(search), staleTime: 2 * 60_000, placeholderData: keepPreviousData });
  const setSearch = (next: JobSearchParams) => {
    if (isLanding && next.page !== search.page && next.query === search.query && next.city === search.city) {
      setUrlParams(next.page && next.page > 1 ? { page: String(next.page) } : {});
      return;
    }
    if (isLanding) navigate(`/jobs?${serializeJobSearchParams(next).toString()}`);
    else setUrlParams(serializeJobSearchParams(next));
  };
  const updateKeyword = (values: JobSearchValues) => setSearch({ ...search, query: values.query || undefined, page: 1 });
  const clear = () => (isLanding ? navigate("/jobs") : setUrlParams(new URLSearchParams()));
  const language = i18n.resolvedLanguage ?? i18n.language;
  const landingCityName = landingCity ? cityName(landingCity, language) : "";
  const landingCategoryName = landingCategory ? t(`home.preferences.items.${landingCategory.key}`) : "";
  const heading = isLanding
    ? landingCategoryName ? t("seo.titleCategory", { category: landingCategoryName, city: landingCityName }) : t("seo.titleCity", { city: landingCityName })
    : t("jobs.title");
  const lead = isLanding ? t(landingCategoryName ? "seo.leadCategory" : "seo.leadCity", { category: landingCategoryName.toLocaleLowerCase(), city: landingCityName, count: jobs.data?.total ?? 0 }) : t("jobs.description");
  useSeo({ title: heading, description: lead });
  const hasFilters = Boolean(search.query || search.region || search.city || search.workModes?.length || search.salaryMin != null || search.salaryMax != null || search.experience || search.employment || search.datePosted);
  const chips = makeChips(search, t, i18n.resolvedLanguage ?? i18n.language);
  return (
    <SiteShell>
      <div className="page-container jobs-page">
        <header className="jobs-page__header">
          <div><h1>{heading}</h1><p>{lead}</p></div>
          <Button className="mobile-filter-button" variant="secondary" leadingIcon={<Filter size={18} />} onClick={() => setFiltersOpen(true)}>{t("jobs.filters")}</Button>
        </header>
        {chips.length ? <div className="active-filters" aria-label={t("jobs.activeFilters")}>{chips.map((chip) => <button key={chip.key} type="button" onClick={() => setSearch({ ...search, ...chip.clear, page: 1 })}>{chip.label}<X size={14} aria-hidden="true" /></button>)}<button className="active-filters__reset" type="button" onClick={clear}>{t("jobs.clearAll")}</button></div> : null}
        <div className="jobs-workspace">
          <aside className="filter-rail" aria-labelledby="filter-title">
            <div className="filter-rail__heading"><h2 id="filter-title">{t("jobs.filters")}</h2>{hasFilters ? <button type="button" onClick={clear}>{t("jobs.clearAll")}</button> : null}</div>
            <JobSearchForm variant="stacked" showCity={false} initialValues={{ query: search.query }} onSubmit={updateKeyword} />
            <JobFilters search={search} onChange={setSearch} onReset={clear} />
          </aside>
          <section className="results-panel" aria-labelledby="results-title">
            <div className="results-toolbar"><h2 id="results-title">{jobs.data ? t("jobs.resultCount", { count: jobs.data.total }) : t("jobs.results")}</h2><label><span>{t("jobs.sortLabel")}</span><select value={search.sort} onChange={(event) => setSearch({ ...search, sort: event.target.value === "oldest" ? "oldest" : "newest", page: 1 })}><option value="newest">{t("jobs.newest")}</option><option value="oldest">{t("jobs.oldest")}</option></select></label></div>
            {jobs.isPending ? <JobListSkeleton label={t("jobs.loading")} /> : null}
            {jobs.isError ? <ErrorState title={t("jobs.errorTitle")} description={t("jobs.errorDescription")} actionLabel={t("common.retry")} onAction={() => void jobs.refetch()} /> : null}
            {jobs.data?.items.length === 0 ? <EmptyState illustration="/illustrations/empty-jobs.webp" title={t("jobs.emptyTitle")} description={t("jobs.emptyDescription")} actionLabel={t("jobs.reset")} onAction={clear} /> : null}
            {jobs.data?.items.length ? <div className="job-list">{jobs.data.items.map((job) => <MarketplaceJobRow key={job.id} job={job} />)}</div> : null}
            {jobs.data ? <AlertSubscribe query={search.query} city={search.city} /> : null}
            {jobs.data && jobs.data.totalPages > 1 ? <div className="results-pagination"><Pagination page={jobs.data.page} totalPages={jobs.data.totalPages} onChange={(page) => setSearch({ ...search, page })} label={t("jobs.pagination")} previousLabel={t("common.previous")} nextLabel={t("common.next")} pageLabel={(page) => t("common.page", { page })} /></div> : null}
          </section>
        </div>
      </div>
      {isLanding && landingCity ? (
        <nav className="seo-links page-container" aria-label={t("seo.related")}>
          <h2>{t("seo.categoriesIn", { city: landingCityName })}</h2>
          <ul>{jobCategories.map((item) => <li key={item.key}><Link to={`/vakansii/${landingCity}/${item.key}`} aria-current={item.key === landingCategory?.key ? "page" : undefined}>{t(`home.preferences.items.${item.key}`)}</Link></li>)}</ul>
          <h2>{t("seo.otherCities")}</h2>
          <ul>{kazakhstanCities.filter((city) => city.id !== landingCity).map((city) => <li key={city.id}><Link to={`/vakansii/${city.id}${landingCategory ? `/${landingCategory.key}` : ""}`}>{city.names[language.startsWith("kk") ? "kk" : "ru"]}</Link></li>)}</ul>
        </nav>
      ) : null}
      <Drawer open={filtersOpen} onClose={() => setFiltersOpen(false)} closeLabel={t("common.close")} title={t("jobs.filters")} description={t("jobs.mobileFiltersDescription")}>
        <JobSearchForm variant="stacked" showCity={false} initialValues={{ query: search.query }} onSubmit={(values) => { updateKeyword(values); setFiltersOpen(false); }} />
        <JobFilters search={search} onChange={setSearch} onReset={clear} />
      </Drawer>
    </SiteShell>
  );
}

function makeChips(search: JobSearchParams, t: (key: string, options?: Record<string, unknown>) => string, language: string) {
  const chips: Array<{ key: string; label: string; clear: Partial<JobSearchParams> }> = [];
  if (search.query) chips.push({ key: "q", label: search.query, clear: { query: undefined } });
  if (search.region) chips.push({ key: "region", label: t(`jobs.region${search.region === "kazakhstan" ? "Kazakhstan" : "International"}`), clear: { region: undefined } });
  if (search.city) chips.push({ key: "city", label: cityName(search.city, language), clear: { city: undefined } });
  for (const mode of search.workModes ?? []) chips.push({ key: `mode-${mode}`, label: t(`employer.workModes.${mode}`), clear: { workModes: search.workModes?.filter((item) => item !== mode) } });
  if ((search.salaryMin != null || search.salaryMax != null) && search.currency) {
    const format = new Intl.NumberFormat(language);
    const range = search.salaryMax != null ? `${format.format(search.salaryMin ?? 0)} – ${format.format(search.salaryMax)}` : `${format.format(search.salaryMin ?? 0)}+`;
    chips.push({ key: "salary", label: `${range} ${search.currency}`, clear: { salaryMin: undefined, salaryMax: undefined, currency: undefined } });
  }
  if (search.experience) chips.push({ key: "experience", label: t(`employer.experienceLevels.${search.experience}`), clear: { experience: undefined } });
  if (search.employment) chips.push({ key: "employment", label: t(`employer.employmentTypes.${search.employment}`), clear: { employment: undefined } });
  if (search.datePosted) chips.push({ key: "date", label: t(`jobs.dateOptions.${search.datePosted}`), clear: { datePosted: undefined } });
  return chips;
}
