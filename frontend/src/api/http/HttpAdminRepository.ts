import { apiClient } from "../client";

export type ModerationStatus = "pending" | "approved" | "rejected";
export type CompanyStatus = "active" | "inactive" | "suspended";

export interface AdminJob {
  id: string;
  title: string;
  companyId: string;
  companyName: string;
  companyStatus: CompanyStatus;
  publicationStatus: string;
  moderationStatus: ModerationStatus;
  updatedAt: string;
}

export interface AdminCompany {
  id: string;
  name: string;
  status: CompanyStatus;
  isVerified: boolean;
  jobCount: number;
}

export interface AdminAuditEvent {
  id: string;
  adminName: string;
  action: "job_moderation" | "company_status" | "job_report" | "job_promotion";
  targetLabel: string;
  previousValue: string;
  newValue: string;
  reason: string;
  createdAt: string;
}

type Snake = Record<string, unknown>;
const camel = <T,>(item: Snake) =>
  Object.fromEntries(Object.entries(item).map(([key, value]) => [key.replace(/_([a-z])/g, (_, c: string) => c.toUpperCase()), value])) as T;
const csrf = (token: string) => ({ headers: { "X-CSRF-Token": token } });

export const adminRepository = {
  async listJobs(status: ModerationStatus | "") {
    const { data } = await apiClient.get<{ items: Snake[] }>("/admin/jobs", { params: status ? { moderation_status: status } : {} });
    return data.items.map((item) => camel<AdminJob>(item));
  },
  async listCompanies() {
    const { data } = await apiClient.get<{ items: Snake[] }>("/admin/companies");
    return data.items.map((item) => camel<AdminCompany>(item));
  },
  async listAuditEvents() {
    const { data } = await apiClient.get<{ items: Snake[] }>("/admin/audit-events");
    return data.items.map((item) => camel<AdminAuditEvent>(item));
  },
  async moderateJob(id: string, status: ModerationStatus, reason: string, token: string) {
    await apiClient.patch(`/admin/jobs/${id}/moderation`, { status, reason }, csrf(token));
  },
  async setCompanyStatus(id: string, status: "active" | "suspended", reason: string, token: string) {
    await apiClient.patch(`/admin/companies/${id}/status`, { status, reason }, csrf(token));
  },
};
