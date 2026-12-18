import { functionalStorageAllowed } from "./cookieConsent";

export interface RecentJob { id: string; title: string; company: string; viewedAt: number }

const KEY = "jobhub.recentJobs";
const LIMIT = 8;

export function readRecentJobs(): RecentJob[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(KEY) || "[]");
    return Array.isArray(value) ? value.filter((item): item is RecentJob => typeof item?.id === "string" && typeof item?.title === "string").slice(0, LIMIT) : [];
  } catch {
    return [];
  }
}

export function rememberJob(job: Omit<RecentJob, "viewedAt">) {
  if (!functionalStorageAllowed()) return;
  try {
    const next = [{ ...job, viewedAt: Date.now() }, ...readRecentJobs().filter((item) => item.id !== job.id)].slice(0, LIMIT);
    localStorage.setItem(KEY, JSON.stringify(next));
  } catch {
    // Private mode or full storage: recently viewed is a convenience only.
  }
}

export function clearRecentJobs() {
  try { localStorage.removeItem(KEY); } catch { /* ignore */ }
}
