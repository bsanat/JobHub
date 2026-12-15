import { Building2, House, MapPin, Share2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router-dom";
import type { JobSummary } from "../../api/models/job";
import { JobSaveButton } from "./JobSaveButton";
import { formatSalary } from "../../lib/formatSalary";
import { displayJobLocation } from "../../lib/jobLocation";
import { companyPresentationFor } from "../../lib/companyPresentation";
import { CompanyLogo } from "./CompanyLogo";
import { SourceTag } from "./SourceTag";
import { isNewJob } from "../../lib/jobSource";
import { useToast } from "../ui/useToast";

export function MarketplaceJobRow({ job }: { job: JobSummary }) {
  const { t, i18n } = useTranslation();
  const location = useLocation();
  const external = job.source.type === "external";
  const company = companyPresentationFor(job);
  const salary = job.salaryRaw || (job.salary ? formatSalary(job.salary, i18n.language, t(`employer.salaryPeriods.${job.salary.period}`)) : "");
  const detailTarget = { pathname: `/jobs/${job.id}` };
  const detailState = { from: `${location.pathname}${location.search}` };
  const tags = [...new Set(job.tags.filter(Boolean))];
  const toast = useToast();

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
    <article className="job-row job-row--offer">
      <div className="job-offer__identity">
        <CompanyLogo job={job} />
        <Link className="job-row__title-link" to={detailTarget} state={detailState}><h3>{job.title}</h3></Link>
        {job.promoted ? <span className="job-top-badge">{t("jobs.top")}</span> : null}
        {isNewJob(job) ? <span className="job-new-badge">{t("jobs.new")}</span> : null}
      </div>
      {salary ? <strong className="job-offer__salary">{salary}</strong> : null}
      <div className="job-offer__tags">
        {tags.slice(0, 4).map((tag) => <span key={tag}>{tag}</span>)}
        {tags.length > 4 ? <span className="job-offer__extra" title={tags.slice(4).join(", ")}>+{tags.length - 4}</span> : null}
        {external ? <SourceTag sourceId={job.source.id} sourceName={job.source.name} /> : null}
      </div>
      <div className="job-offer__meta">
        {job.workMode ? <span className="job-offer__mode"><House size={15} aria-hidden="true" />{t(`employer.workModes.${job.workMode}`)}</span> : null}
        {job.company.id ? <Link className="job-offer__company" to={`/companies/${job.company.id}`} aria-label={`${t("companies.openProfile")}: ${company.name || t("common.notProvided")}`}><Building2 size={15} aria-hidden="true" />{company.name || t("common.notProvided")}</Link> : <span><Building2 size={15} aria-hidden="true" />{company.name || t("common.notProvided")}</span>}
        <span><MapPin size={15} aria-hidden="true" />{displayJobLocation(job, i18n.language) || t("common.notProvided")}</span>
      </div>
      <div className="job-offer__actions">
        <Link className="job-offer__apply" to={detailTarget} state={detailState}>{t("jobCard.apply")}</Link>
        <button type="button" className="job-offer__icon" onClick={() => void share()} aria-label={t("jobCard.share")}><Share2 size={18} aria-hidden="true" /></button>
        <JobSaveButton job={job} compact icon="heart" />
      </div>
    </article>
  );
}
