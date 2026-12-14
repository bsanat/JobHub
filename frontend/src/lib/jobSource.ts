import type { JobSummary } from "../api/models/job";

export type SourceKind = "telegram" | "hh" | "company" | "jobhub" | "other";

const companySites = ["careers", "kzcompany", "greenhouse", "lever", "smartrecruiters", "airastana", "kcell", "halyk", "technodom", "kolesa", "staticcareers"];

export function sourceKind(sourceId: string): SourceKind {
  const provider = sourceId.split(":")[0];
  if (provider === "tgweb" || provider === "telegram") return "telegram";
  if (provider === "hh") return "hh";
  if (provider === "jobhub") return "jobhub";
  return companySites.includes(provider) ? "company" : "other";
}

const DAY = 24 * 60 * 60 * 1000;

/** New = added to JobHub in the last day and not an old posting found late. */
export function isNewJob(job: Pick<JobSummary, "firstSeenAt" | "postedAt">, now = Date.now()): boolean {
  const seen = Date.parse(job.firstSeenAt || "");
  const posted = Date.parse(job.postedAt || "");
  if (Number.isNaN(seen) || now - seen > DAY) return false;
  return Number.isNaN(posted) || now - posted <= 3 * DAY;
}
