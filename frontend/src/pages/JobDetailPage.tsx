import { useQuery } from "@tanstack/react-query";
import { TelegramFollowLink } from "../components/companies/TelegramFollowLink";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { ArrowLeft, BriefcaseBusiness, ExternalLink, MapPin, ShieldAlert } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useParams } from "react-router-dom";
import type { JobSummary } from "../api/models/job";
import { repositories } from "../api/repositories";
import { ErrorState, Skeleton } from "../components/ui/Feedback";
import { SiteShell } from "../layouts/SiteShell";
import { JobSaveButton } from "../components/jobs/JobSaveButton";
import { ApplyAction } from "../components/jobs/ApplyAction";
import { formatSalary } from "../lib/formatSalary";
import { displayJobLocation } from "../lib/jobLocation";
import { companyPresentationFor, companyProfileFor } from "../lib/companyPresentation";
import { SourceTag } from "../components/jobs/SourceTag";
import { SkillMatch } from "../components/growth/JobDetailExtras";
import { useExternalApplyClick, useJobDetailEffects } from "../lib/jobDetailEffects";
import { ReportJob } from "../components/growth/ReportJob";
import { RelatedJobs } from "../components/growth/RelatedJobs";
import { CompanyLogo } from "../components/jobs/CompanyLogo";

interface DetailLocationState { from?: string }

export function JobDetailPage() {
  const { t, i18n } = useTranslation();
  const { jobId = "" } = useParams();
  const location = useLocation();
  const backTo = (location.state as DetailLocationState | null)?.from || "/jobs";
  const job = useQuery({ queryKey: ["jobs", "detail", jobId], queryFn: () => repositories.jobs.getById(jobId), enabled: Boolean(jobId) });
  useJobDetailEffects(job.data);
  const onExternalApply = useExternalApplyClick(job.data);

  return (
    <SiteShell>
      <div className="page-container detail-page">
        <Link className="back-link" to={backTo}><ArrowLeft size={17} aria-hidden="true" />{t("jobDetail.back")}</Link>
        {job.isPending ? <DetailSkeleton label={t("jobDetail.loading")} /> : null}
        {job.isError ? <ErrorState title={t("jobDetail.errorTitle")} description={t("jobDetail.errorDescription")} actionLabel={t("common.retry")} onAction={() => void job.refetch()} secondary={<Link className="text-link" to="/jobs">{t("jobDetail.back")}</Link>} /> : null}
        {job.data ? <div className="detail-layout">
          <article className="detail-content">
            <header>
              <div className="detail-company-identity">
                {job.data.company.id ? <Link className="detail-company-identity__link" to={`/companies/${job.data.company.id}`}>
                  <CompanyLogo job={job.data} size="detail" />
                  <strong>{companyPresentationFor(job.data).name || t("common.notProvided")}</strong>
                </Link> : <>
                  <CompanyLogo job={job.data} size="detail" />
                  <strong>{companyPresentationFor(job.data).name || t("common.notProvided")}</strong>
                </>}
                {job.data.company.id ? <TelegramFollowLink companyId={job.data.company.id} compact /> : null}
              </div>
              <h1>{job.data.title}</h1>
              <div className="detail-facts">
                <span><MapPin size={19} aria-hidden="true" />{displayJobLocation(job.data, i18n.language) || t("common.notProvided")}</span>
                {job.data.salaryRaw || job.data.salary ? <strong>{job.data.salaryRaw || formatSalary(job.data.salary!, i18n.language, t(`employer.salaryPeriods.${job.data.salary!.period}`))}</strong> : null}
                {job.data.employmentType ? <span><BriefcaseBusiness size={19} aria-hidden="true" />{job.data.source.type === "native" ? t(`employer.employmentTypes.${job.data.employmentType}`) : job.data.employmentType}</span> : null}
              </div>
            </header>
            <SkillMatch job={job.data} />
            {job.data.source.id.startsWith("tgweb:") || job.data.source.id.startsWith("telegram") ? <p className="detail-telegram-warning" role="note"><ShieldAlert size={17} aria-hidden="true" />{t("jobDetail.telegramWarning")}</p> : null}
            <div className="detail-source-cue"><span aria-hidden="true" />{t(job.data.source.id.startsWith("kzcompany:") ? "jobDetail.kzImportedFrom" : job.data.source.type === "external" ? "jobDetail.importedFrom" : "jobDetail.publishedBy", { source: job.data.source.name })}</div>
            <section aria-labelledby="about-job-title">
              <h2 id="about-job-title">{t("jobDetail.aboutTitle")}</h2>
              {job.data.source.type === "external" && job.data.summary ? <div className="detail-description detail-description--formatted"><ReactMarkdown remarkPlugins={[remarkGfm]} skipHtml components={{ a: ({ children, href }) => <a href={href} target="_blank" rel="noopener noreferrer nofollow">{children}</a> }}>{job.data.summary}</ReactMarkdown></div> : <p className="detail-description">{job.data.summary || t("jobDetail.noDescription")}</p>}
              {job.data.source.type === "external" && job.data.descriptionKind === "full" && /^## (Обязанности|Требования|Условия|Міндеттері|Талаптар|Шарттар|Responsibilities|Requirements|Conditions)$/m.test(job.data.summary ?? "") ? <p className="detail-note">{t("jobDetail.formattedNote")}</p> : null}
              {job.data.descriptionKind === "snippet" ? <p className="detail-note">{t("jobDetail.snippetNote")}</p> : null}
            </section>
            {job.data.responsibilities ? <DetailListSection title={t("jobDetail.responsibilitiesTitle")} value={job.data.responsibilities} /> : null}
            {job.data.requirements ? <DetailListSection title={t("jobDetail.requirementsTitle")} value={job.data.requirements} /> : null}
            {job.data.niceToHave ? <DetailListSection title={t("jobDetail.niceToHaveTitle")} value={job.data.niceToHave} /> : null}
            {job.data.tags.length ? <section><h2>{t("jobDetail.skillsTitle")}</h2><ul className="detail-tag-list">{job.data.tags.map((skill) => <li key={skill}>{skill}</li>)}</ul></section> : null}
            {job.data.benefits?.length ? <section><h2>{t("jobDetail.benefitsTitle")}</h2><ul className="detail-list">{job.data.benefits.map((benefit) => <li key={benefit}>{benefit}</li>)}</ul></section> : null}
            <RelatedJobs job={job.data} />
          </article>
          <aside className="detail-rail">
            {job.data.application.method === "external" && job.data.application.ctaUrl ? <div className="job-detail-actions">
              <JobSaveButton job={job.data} />
              <a className="external-cta" href={job.data.application.ctaUrl} target="_blank" rel="noopener noreferrer" onClick={onExternalApply}>{t(job.data.source.id.startsWith("kzcompany:") ? "jobDetail.kzApplyCta" : "jobDetail.externalCta")}<ExternalLink size={18} aria-hidden="true" /></a>
              <p className="detail-rail__hint">{t("jobDetail.externalHint", { source: job.data.source.name })}</p>
            </div> : <div className="job-detail-actions"><JobSaveButton job={job.data} /><ApplyAction job={job.data} /></div>}
            <section>
              <h2>{t(job.data.source.id.startsWith("kzcompany:") ? "jobDetail.kzSourceTitle" : "jobDetail.sourceTitle")}</h2>
              <SourceTag sourceId={job.data.source.id} sourceName={job.data.source.name} href={job.data.application.ctaUrl} />
              {job.data.source.id === "arbeitnow:global" ? <a className="detail-source-name" href="https://www.arbeitnow.com" target="_blank" rel="noopener noreferrer"><img className="detail-source-logo" src="/brand/arbeitnow-logo.png" alt={job.data.source.name} /><ExternalLink size={16} aria-hidden="true" /></a> : job.data.source.id.startsWith("kzcompany:") && job.data.application.ctaUrl ? <a className="detail-source-name" href={job.data.application.ctaUrl} target="_blank" rel="noopener noreferrer">{job.data.source.name} · {t("jobDetail.kzSourceLink")} <ExternalLink size={16} aria-hidden="true" /></a> : null}
              {job.data.alsoPublishedOn?.length ? (
                <div className="detail-also">
                  <p>{t("jobDetail.alsoPublished")}</p>
                  <ul>{job.data.alsoPublishedOn.map((item) => <li key={item.url}><a href={item.url} target="_blank" rel="noopener noreferrer nofollow">{item.sourceName}<ExternalLink size={14} aria-hidden="true" /></a></li>)}</ul>
                </div>
              ) : null}
              <dl>
                {job.data.firstSeenAt ? <div><dt>{t("jobDetail.firstSeen")}</dt><dd>{formatDate(job.data.firstSeenAt, i18n.language)}</dd></div> : null}
                {job.data.lastSyncedAt ? <div><dt>{t("jobDetail.lastUpdated")}</dt><dd>{formatDate(job.data.lastSyncedAt, i18n.language)}</dd></div> : null}
              </dl>
            </section>
            <CompanyAbout job={job.data} />
            <ReportJob jobId={job.data.id} />
            {job.data.source.type === "external" ? <section><h2>{t("jobDetail.whyTitle")}</h2><p>{t("jobDetail.whyExternal", { source: job.data.source.name })}</p></section> : null}
          </aside>
        </div> : null}
      </div>
    </SiteShell>
  );
}

function CompanyAbout({ job }: { job: JobSummary }) {
  const { t } = useTranslation();
  const name = companyPresentationFor(job).name;
  const profile = companyProfileFor(name);
  if (!profile) return null;
  return (
    <section className="detail-company">
      <h2>{t("jobDetail.aboutCompany")}</h2>
      <div className="detail-company__head"><CompanyLogo job={job} /><strong>{name}</strong></div>
      <p>{t(`companies.aboutCompanies.${profile.key}`)}</p>
      <a href={profile.websiteUrl} target="_blank" rel="noopener noreferrer">{new URL(profile.websiteUrl).hostname.replace(/^www\./, "")}<ExternalLink size={14} aria-hidden="true" /></a>
    </section>
  );
}

function DetailListSection({ title, value }: { title: string; value: string }) { const items = value.split(/\r?\n/).map((item) => item.trim()).filter(Boolean); return <section><h2>{title}</h2>{items.length > 1 ? <ul className="detail-list">{items.map((item, index) => <li key={`${index}-${item.slice(0, 24)}`}>{item}</li>)}</ul> : <p className="detail-description">{value}</p>}</section>; }

function DetailSkeleton({ label }: { label: string }) {
  return <div className="detail-skeleton" role="status"><span className="visually-hidden">{label}</span><Skeleton className="detail-skeleton__title" /><Skeleton /><Skeleton /><Skeleton className="detail-skeleton__body" /></div>;
}

function formatDate(value: string, language: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : new Intl.DateTimeFormat(language === "kk" ? "kk-KZ" : "ru-RU", { day: "2-digit", month: "2-digit", year: "numeric", timeZone: "Asia/Almaty" }).format(date);
}
