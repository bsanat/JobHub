import { useEffect } from "react";
import type { JobSummary } from "../api/models/job";
import { growthRepository } from "../api/http/HttpGrowthRepository";
import { useAuth } from "../app/authContext";
import { companyPresentationFor } from "./companyPresentation";
import { jobPostingLd } from "./jobPostingLd";
import { rememberJob } from "./recentJobs";
import { useSeo } from "./seo";
import { extractSkills } from "./skills";

/** Page title, Google Jobs markup, a view counter and "recently viewed". */
export function useJobDetailEffects(job?: JobSummary) {
  const company = job ? companyPresentationFor(job).name : "";
  useSeo({
    title: job ? [job.title, company].filter(Boolean).join(" — ") : undefined,
    description: job?.summary?.replace(/[#*_>]/g, "").replace(/\s+/g, " ").trim(),
    jsonLd: job ? jobPostingLd(job, window.location.origin) : undefined,
  });
  const id = job?.id;
  useEffect(() => {
    if (!id || !job) return;
    growthRepository.track(id, "view");
    rememberJob({ id, title: job.title, company });
    // Count one view per opened vacancy, not per re-render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);
}

/** Records an outbound "apply on the company site" click for statistics and "My applications". */
export function useExternalApplyClick(job?: JobSummary) {
  const auth = useAuth();
  return () => {
    if (!job) return;
    growthRepository.track(job.id, "apply_click");
    if (auth.session?.user.role === "job_seeker") void growthRepository.recordExternalApply(job.id, auth.session.csrfToken).catch(() => undefined);
  };
}

export function jobSkills(job: JobSummary) {
  const fromText = extractSkills([job.title, job.summary, job.requirements, job.responsibilities].filter(Boolean).join("\n"));
  return [...new Set([...job.tags, ...fromText])].slice(0, 12);
}

