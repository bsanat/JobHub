import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Clock3, ShieldCheck, XCircle } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { adminRepository, type ModerationStatus } from "../api/http/HttpAdminRepository";
import { useAuth } from "../app/authContext";
import { Button } from "../components/ui/Button";
import { Badge } from "../components/ui/DataDisplay";
import { EmptyState, ErrorState, Skeleton } from "../components/ui/Feedback";
import { Tabs } from "../components/ui/Navigation";
import { useToast } from "../components/ui/useToast";
import { SiteShell } from "../layouts/SiteShell";
import { PromoteButtons, ReportsPanel, SourcesPanel } from "../components/growth/AdminGrowthPanels";

type Tab = "jobs" | "reports" | "sources" | "companies" | "audit";
const statusTone = { pending: "warning", approved: "success", rejected: "error", active: "success", inactive: "neutral", suspended: "error" } as const;

export function AdminPage() {
  const { t, i18n } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const toast = useToast();
  const [tab, setTab] = useState<Tab>("jobs");
  const [filter, setFilter] = useState<ModerationStatus | "">("pending");
  const jobs = useQuery({ queryKey: ["admin", "jobs", filter], queryFn: () => adminRepository.listJobs(filter), enabled: tab === "jobs" });
  const companies = useQuery({ queryKey: ["admin", "companies"], queryFn: adminRepository.listCompanies, enabled: tab === "companies" });
  const audit = useQuery({ queryKey: ["admin", "audit"], queryFn: adminRepository.listAuditEvents, enabled: tab === "audit" });
  const formatDate = (value: string) => new Date(value).toLocaleString(i18n.language === "ru" ? "ru-RU" : "kk-KZ", { dateStyle: "medium", timeStyle: "short" });

  const change = useMutation({
    mutationFn: ({ kind, id, status }: { kind: "job" | "company"; id: string; status: string }) => {
      // Rejecting or suspending needs a reason for the audit log; approving does not.
      const needsReason = status === "rejected" || status === "suspended";
      const reason = needsReason ? window.prompt(t("admin.reasonPrompt"))?.trim() ?? null : "";
      if (reason === null) return Promise.resolve(false);
      return (kind === "job"
        ? adminRepository.moderateJob(id, status as ModerationStatus, reason, session!.csrfToken)
        : adminRepository.setCompanyStatus(id, status as "active" | "suspended", reason, session!.csrfToken)
      ).then(() => true);
    },
    onSuccess: async (changed) => {
      if (!changed) return;
      await client.invalidateQueries({ queryKey: ["admin"] });
      toast.showToast({ title: t("admin.updated") });
    },
    onError: () => toast.showToast({ tone: "error", title: t("admin.updateError") }),
  });
  const valueLabel = (action: string, value: string) => {
    if (action === "job_report") return t(`admin.reports.resolution.${value}`, { defaultValue: value });
    if (action === "job_promotion") return value ? t("admin.promotion.days", { count: Number.parseInt(value, 10) || 0 }) : "—";
    return t(action === "job_moderation" ? `admin.filters.${value}` : `admin.companyStatus.${value}`, { defaultValue: value });
  };
  const busy = (id: string) => change.isPending && change.variables?.id === id;

  return (
    <SiteShell>
      <main className="admin-page page-container">
        <header className="admin-page__header">
          <span className="admin-page__icon" aria-hidden="true"><ShieldCheck size={24} /></span>
          <div>
            <p className="auth-eyebrow">{t("auth.adminEyebrow")}</p>
            <h1>{t("admin.title")}</h1>
            <p>{t("admin.description")}</p>
          </div>
        </header>
        <Tabs label={t("admin.title")} activeId={tab} onChange={(id) => setTab(id as Tab)} tabs={[
          { id: "jobs", label: t("admin.tabs.jobs") },
          { id: "reports", label: t("admin.tabs.reports") },
          { id: "sources", label: t("admin.tabs.sources") },
          { id: "companies", label: t("admin.tabs.companies") },
          { id: "audit", label: t("admin.tabs.audit") },
        ]} />

        {tab === "jobs" ? (
          <section className="admin-panel" aria-label={t("admin.tabs.jobs")}>
            <div className="admin-filter" role="group" aria-label={t("admin.filterLabel")}>
              {(["pending", "approved", "rejected", ""] as const).map((value) => (
                <button key={value || "all"} type="button" aria-pressed={filter === value} onClick={() => setFilter(value)}>
                  {t(`admin.filters.${value || "all"}`)}
                </button>
              ))}
            </div>
            {jobs.isPending ? <Skeleton className="admin-skeleton" /> : jobs.isError ? (
              <ErrorState title={t("admin.loadError")} description={t("admin.loadErrorHint")} actionLabel={t("common.retry")} onAction={() => void jobs.refetch()} />
            ) : jobs.data.length === 0 ? (
              <EmptyState title={t("admin.emptyJobs")} description={t("admin.emptyJobsHint")} />
            ) : (
              <ul className="admin-list">
                {jobs.data.map((job) => (
                  <li key={job.id} className="admin-row">
                    <div className="admin-row__main">
                      <Link to={`/jobs/${job.id}`}><strong>{job.title}</strong></Link>
                      <span>{job.companyName} · {t(`admin.publication.${job.publicationStatus}`, { defaultValue: job.publicationStatus })} · {formatDate(job.updatedAt)}</span>
                    </div>
                    <Badge tone={statusTone[job.moderationStatus]}>{t(`admin.filters.${job.moderationStatus}`)}</Badge>
                    <div className="admin-row__actions">
                      {job.moderationStatus !== "approved" ? <Button size="sm" variant="success" isLoading={busy(job.id)} onClick={() => change.mutate({ kind: "job", id: job.id, status: "approved" })}><CheckCircle2 size={16} />{t("admin.approve")}</Button> : null}
                      {job.moderationStatus !== "rejected" ? <Button size="sm" variant="danger" disabled={busy(job.id)} onClick={() => change.mutate({ kind: "job", id: job.id, status: "rejected" })}><XCircle size={16} />{t("admin.reject")}</Button> : null}
                      {job.moderationStatus !== "pending" ? <Button size="sm" variant="warning" disabled={busy(job.id)} onClick={() => change.mutate({ kind: "job", id: job.id, status: "pending" })}><Clock3 size={16} />{t("admin.toPending")}</Button> : null}
                      {job.moderationStatus === "approved" ? <PromoteButtons jobId={job.id} /> : null}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        ) : null}

        {tab === "reports" ? <section className="admin-panel" aria-label={t("admin.tabs.reports")}><ReportsPanel /></section> : null}
        {tab === "sources" ? <section className="admin-panel" aria-label={t("admin.tabs.sources")}><SourcesPanel /></section> : null}

        {tab === "companies" ? (
          <section className="admin-panel" aria-label={t("admin.tabs.companies")}>
            {companies.isPending ? <Skeleton className="admin-skeleton" /> : companies.isError ? (
              <ErrorState title={t("admin.loadError")} description={t("admin.loadErrorHint")} actionLabel={t("common.retry")} onAction={() => void companies.refetch()} />
            ) : companies.data.length === 0 ? <EmptyState title={t("admin.emptyCompanies")} description={t("admin.emptyHint")} /> : (
              <ul className="admin-list">
                {companies.data.map((company) => (
                  <li key={company.id} className="admin-row">
                    <div className="admin-row__main">
                      <Link to={`/companies/${company.id}`}><strong>{company.name}</strong></Link>
                      <span>{t("admin.jobCount", { count: company.jobCount })}{company.isVerified ? ` · ${t("admin.verified")}` : ""}</span>
                    </div>
                    <Badge tone={statusTone[company.status]}>{t(`admin.companyStatus.${company.status}`)}</Badge>
                    <div className="admin-row__actions">
                      {company.status === "suspended"
                        ? <Button size="sm" variant="success" isLoading={busy(company.id)} onClick={() => change.mutate({ kind: "company", id: company.id, status: "active" })}>{t("admin.restore")}</Button>
                        : <Button size="sm" variant="danger" disabled={busy(company.id)} onClick={() => change.mutate({ kind: "company", id: company.id, status: "suspended" })}>{t("admin.suspend")}</Button>}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        ) : null}

        {tab === "audit" ? (
          <section className="admin-panel" aria-label={t("admin.tabs.audit")}>
            {audit.isPending ? <Skeleton className="admin-skeleton" /> : audit.isError ? (
              <ErrorState title={t("admin.loadError")} description={t("admin.loadErrorHint")} actionLabel={t("common.retry")} onAction={() => void audit.refetch()} />
            ) : audit.data.length === 0 ? <EmptyState title={t("admin.emptyAudit")} description={t("admin.emptyHint")} /> : (
              <ul className="admin-list">
                {audit.data.map((event) => (
                  <li key={event.id} className="admin-row admin-row--audit">
                    <div className="admin-row__main">
                      <strong>{event.targetLabel || "—"}</strong>
                      <span>{t(`admin.actions.${event.action}`)}: {valueLabel(event.action, event.previousValue)} → {valueLabel(event.action, event.newValue)}{event.reason ? ` · ${event.reason}` : ""}</span>
                    </div>
                    <span className="admin-row__meta">{event.adminName}<br />{formatDate(event.createdAt)}</span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        ) : null}
      </main>
    </SiteShell>
  );
}
