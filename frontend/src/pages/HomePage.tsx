import { useQuery } from "@tanstack/react-query";
import {
  ArrowRight, BarChart3, BriefcaseBusiness, Code2, Factory, GraduationCap, Handshake, HardHat, Headset, Landmark,
  MapPin, Megaphone, Palette, Plane, RadioTower, Scale, ShoppingBag, Stethoscope, Truck, Users, UtensilsCrossed, Zap,
  type LucideIcon,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router-dom";
import type { JobSearchParams, JobSummary } from "../api/models/job";
import { repositories } from "../api/repositories";
import { SourceTag } from "../components/jobs/SourceTag";
import { isNewJob } from "../lib/jobSource";
import { CompanyLogo } from "../components/jobs/CompanyLogo";
import { JobSaveButton } from "../components/jobs/JobSaveButton";
import { JobSearchForm, type JobSearchValues } from "../components/jobs/JobSearchForm";
import { ErrorState, JobListSkeleton } from "../components/ui/Feedback";
import { SiteShell } from "../layouts/SiteShell";
import { companyPresentationFor } from "../lib/companyPresentation";
import { displayJobLocation } from "../lib/jobLocation";
import { serializeJobSearchParams } from "../lib/jobSearchParams";
import { usePreferredSearchCity } from "../lib/searchCityPreference";

const quickLinks = [
  { key: "internships", href: jobsHref({ query: "стаж" }) },
  { key: "astana", href: jobsHref({ city: "astana" }) },
  { key: "almaty", href: jobsHref({ city: "almaty" }) },
  { key: "airAstana", href: jobsHref({ query: "Air Astana" }) },
] as const;

interface LandingLink {
  key: string;
  count: number;
  href: string;
  icon: LucideIcon;
}

export function HomePage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const preferredCity = usePreferredSearchCity();
  const jobsQuery = useQuery({
    queryKey: ["jobs", "landing", "all"],
    queryFn: async () => {
      const firstPage = await repositories.jobs.search({ page: 1, pageSize: 100, sort: "newest" });
      if (firstPage.totalPages <= 1) return firstPage.items;
      const remainingPages = await Promise.all(
        Array.from({ length: firstPage.totalPages - 1 }, (_, index) =>
          repositories.jobs.search({ page: index + 2, pageSize: 100, sort: "newest" }),
        ),
      );
      return [firstPage, ...remainingPages].flatMap((page) => page.items);
    },
  });
  const jobs = jobsQuery.data ?? [];
  const hotJobs = jobs.slice(0, 6);
  const companies = topCompanies(jobs);
  const preferences = preferenceLinks(jobs);

  const search = (values: JobSearchValues) => {
    const params = serializeJobSearchParams({
      query: values.query || undefined,
      city: values.city || undefined,
      sort: "newest",
      page: 1,
    });
    void navigate({ pathname: "/jobs", search: params.toString() });
  };

  return (
    <SiteShell variant="landing">
      <section className="landing-hero landing-hero--search">
        <div className="page-container landing-hero__inner">
          <h1>{t("home.title")}</h1>
          <JobSearchForm variant="hero" initialValues={{ city: preferredCity }} onSubmit={search} />
          <nav className="landing-quick" aria-label={t("home.hints")}>
            <span>{t("home.hints")}</span>
            {quickLinks.map(({ key, href }) => (
              <Link key={key} to={href}>{t(`home.collections.items.${key}.title`)}</Link>
            ))}
            {preferences.filter((item) => item.count > 0).slice(0, 4).map(({ key, href }) => (
              <Link key={key} to={href}>{t(`home.preferences.items.${key}`)}</Link>
            ))}
          </nav>
        </div>
      </section>

      <section className="landing-section page-container" aria-labelledby="hot-jobs-title">
        <SectionHeading id="hot-jobs-title" title={t("home.trending.title")} description={t("home.trending.description")} href="/jobs" action={t("home.viewAll")} />
        {jobsQuery.isPending ? <JobListSkeleton label={t("jobs.loading")} /> : null}
        {jobsQuery.isError ? <ErrorState title={t("jobs.errorTitle")} description={t("jobs.errorDescription")} actionLabel={t("common.retry")} onAction={() => void jobsQuery.refetch()} /> : null}
        {hotJobs.length ? <div className="landing-jobs">{hotJobs.map((job) => <HomeJobCard key={job.id} job={job} />)}</div> : null}
      </section>

      <section className="landing-companies-section page-container" aria-labelledby="top-companies-title">
        <SectionHeading id="top-companies-title" title={t("home.topCompanies.title")} description={t("home.topCompanies.description")} href="/companies" action={t("home.topCompanies.action")} />
        {companies.length ? (
          <ul className="landing-companies">
            {companies.map(({ name, count, representative }) => (
              <li key={name}>
                <Link to={jobsHref({ query: name })}>
                  <CompanyLogo job={representative} size="detail" />
                  <strong>{name}</strong>
                  <span>{t("home.jobsCount", { count })}</span>
                  <ArrowRight size={18} aria-hidden="true" />
                </Link>
              </li>
            ))}
          </ul>
        ) : null}
      </section>

      <section className="landing-section page-container" aria-labelledby="categories-title">
        <SectionHeading id="categories-title" title={t("home.preferences.title")} description={t("home.preferences.description")} />
        <ul className="landing-categories">
          {preferences.map(({ key, count, href, icon: Icon }) => (
            <li key={key}>
              <Link to={href} className={`landing-category landing-category--${key}`}>
                <span className="landing-category__icon" aria-hidden="true"><Icon size={22} strokeWidth={2} /></span>
                <strong>{t(`home.preferences.items.${key}`)}</strong>
                <span>{t("home.jobsCount", { count })}</span>
              </Link>
            </li>
          ))}
        </ul>
      </section>
    </SiteShell>
  );
}

function SectionHeading({ id, title, description, href, action }: { id: string; title: string; description: string; href?: string; action?: string }) {
  return <div className="home-section-heading"><div><h2 id={id}>{title}</h2><p>{description}</p></div>{href && action ? <Link to={href}>{action}<ArrowRight size={17} aria-hidden="true" /></Link> : null}</div>;
}

function HomeJobCard({ job }: { job: JobSummary }) {
  const { t, i18n } = useTranslation();
  const company = companyPresentationFor(job);
  const location = displayJobLocation(job, i18n.language);
  return (
    <article className="landing-job">
      <JobSaveButton job={job} compact />
      <Link to={`/jobs/${job.id}`}>
        <span className="landing-job__company"><CompanyLogo job={job} /><span>{company.name}</span></span>
        <h3>{job.title}{isNewJob(job) ? <span className="job-new-badge">{t("jobs.new")}</span> : null}</h3>
        <span className="landing-job__meta">
          {location ? <span><MapPin size={15} aria-hidden="true" />{location}</span> : null}
          {job.employmentType ? <span><BriefcaseBusiness size={15} aria-hidden="true" />{job.employmentType}</span> : null}
          <SourceTag sourceId={job.source.id} sourceName={job.source.name} />
        </span>
      </Link>
    </article>
  );
}

function topCompanies(jobs: JobSummary[]) {
  const companies = new Map<string, { name: string; count: number; representative: JobSummary }>();
  jobs.forEach((job) => {
    const name = companyPresentationFor(job).name || job.company.name;
    const current = companies.get(name);
    if (current) current.count += 1;
    else companies.set(name, { name, count: 1, representative: job });
  });
  return [...companies.values()].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name)).slice(0, 8);
}

// Twenty job categories; counts come from title, category and company text.
const categories: { key: string; query: string; icon: LucideIcon; matches: RegExp }[] = [
  { key: "it", query: "разработ", icon: Code2, matches: /(разработ|программист|developer|backend|frontend|devops|\bqa\b|software|information technology|\bit\b)/i },
  { key: "sales", query: "продаж", icon: Handshake, matches: /(продаж|sales|менеджер по работе с клиентами)/i },
  { key: "marketing", query: "маркет", icon: Megaphone, matches: /(маркет|marketing|brand|smm|реклам)/i },
  { key: "finance", query: "финанс", icon: Landmark, matches: /(финанс|financ|бухгалт|accountant|аудит|audit|банк)/i },
  { key: "engineering", query: "инженер", icon: Factory, matches: /(инженер|engineer|производств|manufactur|технолог)/i },
  { key: "customerService", query: "обслужив", icon: Headset, matches: /(обслужив|support|customer|клиент|call.?center|оператор)/i },
  { key: "hr", query: "HR", icon: Users, matches: /(human resource|\bhr\b|персонал|рекрут|recruit|талант)/i },
  { key: "aviation", query: "Air Astana", icon: Plane, matches: /(air astana|pilot|пилот|cabin crew|бортпровод|aviation|авиа)/i },
  { key: "logistics", query: "логист", icon: Truck, matches: /(логист|logistic|склад|warehouse|водител|driver|курьер|courier|supply chain)/i },
  { key: "medicine", query: "врач", icon: Stethoscope, matches: /(врач|медиц|medical|doctor|nurse|медсестр|фармац|pharm)/i },
  { key: "education", query: "учитель", icon: GraduationCap, matches: /(учител|преподав|teacher|tutor|образован|education)/i },
  { key: "design", query: "дизайн", icon: Palette, matches: /(дизайн|design|ux|ui\b|иллюстр|креатив|creative)/i },
  { key: "construction", query: "строит", icon: HardHat, matches: /(строит|construction|прораб|архитект|architect|недвижим|real estate)/i },
  { key: "retail", query: "продав", icon: ShoppingBag, matches: /(продав|кассир|cashier|retail|розниц|магазин|merchandis)/i },
  { key: "hospitality", query: "повар", icon: UtensilsCrossed, matches: /(повар|cook|chef|официант|waiter|бариста|barista|гостиниц|hotel|ресторан)/i },
  { key: "legal", query: "юрист", icon: Scale, matches: /(юрист|юридич|lawyer|legal|адвокат|compliance)/i },
  { key: "management", query: "руководител", icon: BriefcaseBusiness, matches: /(руководител|директор|director|head of|manager|менеджер проект|консалт|consult)/i },
  { key: "analytics", query: "аналитик", icon: BarChart3, matches: /(аналит|analyst|analytics|data|данн)/i },
  { key: "energy", query: "нефт", icon: Zap, matches: /(нефт|газ|oil|gas|энерг|energy|горн|mining)/i },
  { key: "telecom", query: "телеком", icon: RadioTower, matches: /(телеком|telecom|сетев|network|связ|kcell|beeline|tele2)/i },
];

function preferenceLinks(jobs: JobSummary[]): LandingLink[] {
  return categories.map((item) => ({ key: item.key, icon: item.icon, href: jobsHref({ query: item.query }), count: jobs.filter((job) => item.matches.test(`${job.title} ${job.category ?? ""} ${job.company.name}`)).length }));
}

function jobsHref(params: JobSearchParams) {
  const search = serializeJobSearchParams({ ...params, sort: "newest", page: 1 });
  return `/jobs?${search.toString()}`;
}
