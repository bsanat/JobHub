import type { JobSummary } from "../api/models/job";
import { cityName } from "./cities";
import { companyPresentationFor, companyProfileFor } from "./companyPresentation";

const employment: Record<string, string> = { full_time: "FULL_TIME", part_time: "PART_TIME", contract: "CONTRACTOR", temporary: "TEMPORARY", internship: "INTERN" };

/** schema.org JobPosting for Google Jobs. Only fields the page itself shows. */
export function jobPostingLd(job: JobSummary, origin: string): object {
  const company = companyPresentationFor(job);
  const profile = companyProfileFor(company.name);
  const logo = company.logoUrl ? new URL(company.logoUrl, origin).toString() : undefined;
  const city = cityName(job.cityId, "ru");
  const posted = job.postedAt || job.publishedAt || job.firstSeenAt;
  const expires = job.expiresAt || job.externalExpiresAt;
  const ld: Record<string, unknown> = {
    "@context": "https://schema.org/",
    "@type": "JobPosting",
    title: job.title,
    description: [job.summary, job.responsibilities, job.requirements].filter(Boolean).join("\n\n") || job.title,
    hiringOrganization: { "@type": "Organization", name: company.name || job.company.name, ...(profile ? { sameAs: profile.websiteUrl } : {}), ...(logo ? { logo } : {}) },
    jobLocation: { "@type": "Place", address: { "@type": "PostalAddress", addressCountry: "KZ", ...(city ? { addressLocality: city } : {}) } },
    identifier: { "@type": "PropertyValue", name: "JobHub", value: job.id },
    url: `${origin}/jobs/${job.id}`,
    directApply: job.application.method === "internal",
  };
  if (posted) ld.datePosted = posted.slice(0, 10);
  if (expires) ld.validThrough = expires;
  if (job.workMode === "remote") ld.jobLocationType = "TELECOMMUTE";
  const type = employment[String(job.employmentType ?? "")];
  if (type) ld.employmentType = type;
  if (job.salary) {
    ld.baseSalary = { "@type": "MonetaryAmount", currency: job.salary.currency, value: { "@type": "QuantitativeValue", ...(job.salary.min != null ? { minValue: job.salary.min } : {}), ...(job.salary.max != null ? { maxValue: job.salary.max } : {}), unitText: job.salary.period === "year" ? "YEAR" : "MONTH" } };
  }
  return ld;
}
