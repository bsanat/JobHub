import { useState } from "react";
import { MapPin, Share2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router-dom";
import type { JobSummary } from "../../api/models/job";
import { JobSaveButton } from "./JobSaveButton";
import { formatSalary } from "../../lib/formatSalary";
import { displayJobLocation } from "../../lib/jobLocation";
import { companyPresentationFor, companyProfileFor } from "../../lib/companyPresentation";
import { plainSnippet, relativeDay, stackFor } from "../../lib/jobCardText";
import { CompanyLogo } from "./CompanyLogo";
import { SourceTag } from "./SourceTag";
import { isNewJob } from "../../lib/jobSource";
import { useToast } from "../ui/useToast";

/** Vacancy card for lists: who, what, where, stack, what to do, about the company, apply. */
export function MarketplaceJobRow({ job }: { job: JobSummary }) {
  const { t, i18n } = useTranslation();
  const toast = useToast();
  const location = useLocation();
  const [now] = useState(() => Date.now());
  const company = companyPresentationFor(job);
  const companyName = company.name || job.company.name;
  const profile = companyName ? companyProfileFor(companyName) : undefined;
  const salary = job.salaryRaw || (job.salary ? formatSalary(job.salary, i18n.language, t(`employer.salaryPeriods.${job.salary.period}`)) : "");
  const detail = { pathname: `/jobs/${job.id}` };
  const detailState = { from: `${location.pathname}${location.search}` };
  const stack = stackFor(job);
  const todo = job.summary ? plainSnippet(job.summary) : "";
  const when = relativeDay(job.postedAt || job.firstSeenAt, i18n.language, now);
  const place = displayJobLocation(job, i18n.language);

  const share = async () => {
    const url = `${window.location.origin}/jobs/${job.id}`;
    try {
      if (navigator.share) await navigator.share({ title: job.title, url });
      else {
        await navigator.clipboard.writeText(url);
        toast.showToast({ title: t("jobCard.linkCopied") });
      }
    } catch {
      // The visitor closed the share sheet: nothing to report.
    }
  };

  return (
    <article className="job-card">
      <header className="job-card__head">
        <div className="job-card__brand">
          <CompanyLogo job={job} />
          {job.source.type === "external" ? <SourceTag sourceId={job.source.id} sourceName={job.source.name} /> : null}
        </div>
        {when ? <time className="job-card__when" dateTime={job.postedAt || job.firstSeenAt}>{when}</time> : null}
      </header>

      <h3 className="job-card__title">
        <Link to={detail} state={detailState}>{job.title}</Link>
        {job.promoted ? <span className="job-top-badge">{t("jobs.top")}</span> : null}
        {isNewJob(job) ? <span className="job-new-badge">{t("jobs.new")}</span> : null}
      </h3>
      {companyName ? (
        <p className="job-card__company">
          {t("jobCard.at")}{" "}
          {job.company.id ? <Link to={`/companies/${job.company.id}`}>{companyName}</Link> : <span>{companyName}</span>}
        </p>
      ) : null}

      {salary ? <p className="job-card__salary">{salary}</p> : null}

      <div className="job-card__chips">
        {place ? <span className="job-card__chip"><MapPin size={15} aria-hidden="true" />{place}</span> : null}
        {job.workMode ? <span className="job-card__chip job-card__chip--mode">{t(`employer.workModes.${job.workMode}`)}</span> : null}
      </div>

      {stack.length ? (
        <div className="job-card__stack">
          <strong>{t("jobCard.stack")}</strong>
          <ul>{stack.map((skill) => <li key={skill}>{skill}</li>)}</ul>
        </div>
      ) : null}

      {todo ? <p className="job-card__text"><strong>{t("jobCard.todo")}</strong> {todo}</p> : null}
      {profile ? <p className="job-card__text"><strong>{t("jobCard.about")}</strong> {t(`companies.aboutCompanies.${profile.key}`)}</p> : null}

      <footer className="job-card__actions">
        <Link className="job-card__apply" to={detail} state={detailState}>{t("jobCard.apply")}</Link>
        <button type="button" className="job-card__icon" onClick={() => void share()} aria-label={t("jobCard.share")}><Share2 size={20} aria-hidden="true" /></button>
        <JobSaveButton job={job} compact icon="heart" />
      </footer>
    </article>
  );
}
