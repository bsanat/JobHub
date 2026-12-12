import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import type { JobSummary } from "../../api/models/job";
import { repositories } from "../../api/repositories";
import { CompanyLogo } from "../jobs/CompanyLogo";
import { companyPresentationFor } from "../../lib/companyPresentation";
import { displayJobLocation } from "../../lib/jobLocation";
import { titleKeyword } from "../../lib/skills";

function RelatedList({ title, jobs }: { title: string; jobs: JobSummary[] }) {
  const { i18n } = useTranslation();
  if (!jobs.length) return null;
  return (
    <section className="related-jobs">
      <h2>{title}</h2>
      <ul>
        {jobs.map((job) => (
          <li key={job.id}>
            <Link to={`/jobs/${job.id}`}>
              <CompanyLogo job={job} />
              <span><strong>{job.title}</strong><small>{[companyPresentationFor(job).name, displayJobLocation(job, i18n.language)].filter(Boolean).join(" · ")}</small></span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** "Similar vacancies" and "More from this company" under a vacancy. */
export function RelatedJobs({ job }: { job: JobSummary }) {
  const { t } = useTranslation();
  const keyword = titleKeyword(job.title);
  const company = companyPresentationFor(job).name;
  const similar = useQuery({
    queryKey: ["jobs", "similar", job.id, keyword, job.cityId],
    queryFn: () => repositories.jobs.search({ query: keyword, city: job.cityId, sort: "newest", page: 1, pageSize: 7 }),
    enabled: Boolean(keyword),
    staleTime: 5 * 60_000,
  });
  const sameCompany = useQuery({
    queryKey: ["jobs", "company", job.id, company],
    queryFn: () => repositories.jobs.search({ query: company, sort: "newest", page: 1, pageSize: 6 }),
    enabled: company.length > 1,
    staleTime: 5 * 60_000,
  });
  const companyJobs = (sameCompany.data?.items ?? []).filter((item) => item.id !== job.id && companyPresentationFor(item).name === company).slice(0, 5);
  const companyIds = new Set(companyJobs.map((item) => item.id));
  const similarJobs = (similar.data?.items ?? []).filter((item) => item.id !== job.id && !companyIds.has(item.id)).slice(0, 6);
  return (
    <>
      <RelatedList title={t("related.similar")} jobs={similarJobs} />
      <RelatedList title={t("related.company", { company })} jobs={companyJobs} />
    </>
  );
}
