import { apiClient } from "../client";

type Snake = Record<string, unknown>;
const camel = <T,>(item: Snake) =>
  Object.fromEntries(Object.entries(item).map(([key, value]) => [key.replace(/_([a-z])/g, (_, c: string) => c.toUpperCase()), value])) as T;
const csrf = (token: string) => ({ headers: { "X-CSRF-Token": token } });

export type AlertChannel = "telegram" | "email";
export type ReportReason = "scam" | "closed" | "duplicate" | "other";
export type JobEventKind = "view" | "save" | "apply_click";

export interface ReportGroup { jobId: string; title: string; company: string; source: string; count: number; reasons: ReportReason[]; comments: string[]; hidden: boolean; lastAt: string }
export interface SourceHealth { source: string; name: string; enabled: boolean; listedJobs: number; lastRunAt?: string; lastStatus: string; lastError: string; lastFetched: number; lastInserted: number; failingStreak: number }
export interface JobStat { jobId: string; title: string; status: string; views: number; saves: number; applyClicks: number; applications: number }
export interface ExternalApply { jobId: string; title: string; company: string; source: string; url: string; open: boolean; createdAt: string }

export const growthRepository = {
  async createAlert(input: { channel: AlertChannel; query: string; city: string; language: string; email?: string }) {
    const { data } = await apiClient.post<{ status: string; bot_url?: string }>("/alerts", input);
    return { status: data.status, botUrl: data.bot_url };
  },
  async confirmAlert(code: string) {
    await apiClient.post("/alerts/confirm", { code });
  },
  async unsubscribe(token: string) {
    await apiClient.post("/alerts/unsubscribe", { token });
  },
  async report(jobId: string, reason: ReportReason, comment: string) {
    await apiClient.post(`/jobs/${jobId}/reports`, { reason, comment });
  },
  /** Statistics are best effort: a failed counter never bothers the visitor. */
  track(jobId: string, kind: JobEventKind) {
    void apiClient.post(`/jobs/${jobId}/events`, { kind }).catch(() => undefined);
  },
  async listReports() {
    const { data } = await apiClient.get<{ items: Snake[] }>("/admin/reports");
    return data.items.map((item) => camel<ReportGroup>(item));
  },
  async resolveReports(jobId: string, resolution: "hidden" | "kept", token: string) {
    await apiClient.post(`/admin/reports/${jobId}`, { resolution }, csrf(token));
  },
  async listSources() {
    const { data } = await apiClient.get<{ items: Snake[] }>("/admin/sources");
    return data.items.map((item) => camel<SourceHealth>(item));
  },
  async promote(jobId: string, days: number, token: string) {
    await apiClient.post(`/admin/jobs/${jobId}/promotion`, { days }, csrf(token));
  },
  async employerStats() {
    const { data } = await apiClient.get<{ items: Snake[] }>("/employer/stats");
    return data.items.map((item) => camel<JobStat>(item));
  },
  async startClaim(email: string, token: string) {
    await apiClient.post("/employer/company/claim", { email }, csrf(token));
  },
  async verifyClaim(code: string, token: string) {
    await apiClient.post("/employer/company/claim/verify", { code }, csrf(token));
  },
  async recordExternalApply(jobId: string, token: string) {
    await apiClient.post("/me/external-applies", { job_id: jobId }, csrf(token));
  },
  async listExternalApplies() {
    const { data } = await apiClient.get<{ items: Snake[] }>("/me/external-applies");
    return data.items.map((item) => camel<ExternalApply>(item));
  },
};
