import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, EyeOff, Rocket } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { growthRepository } from "../../api/http/HttpGrowthRepository";
import { useAuth } from "../../app/authContext";
import { Button } from "../ui/Button";
import { Badge } from "../ui/DataDisplay";
import { EmptyState, ErrorState, Skeleton } from "../ui/Feedback";
import { useToast } from "../ui/useToast";

function useFormatDate() {
  const { i18n } = useTranslation();
  return (value?: string) => (value ? new Date(value).toLocaleString(i18n.language === "ru" ? "ru-RU" : "kk-KZ", { dateStyle: "medium", timeStyle: "short" }) : "—");
}

/** Complaints from visitors, grouped by vacancy. Hiding removes the vacancy from the site. */
export function ReportsPanel() {
  const { t } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const toast = useToast();
  const formatDate = useFormatDate();
  const reports = useQuery({ queryKey: ["admin", "reports"], queryFn: growthRepository.listReports });
  const resolve = useMutation({
    mutationFn: ({ jobId, resolution }: { jobId: string; resolution: "hidden" | "kept" }) => growthRepository.resolveReports(jobId, resolution, session!.csrfToken),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["admin"] });
      toast.showToast({ title: t("admin.updated") });
    },
    onError: () => toast.showToast({ tone: "error", title: t("admin.updateError") }),
  });
  if (reports.isPending) return <Skeleton className="admin-skeleton" />;
  if (reports.isError) return <ErrorState title={t("admin.loadError")} description={t("admin.loadErrorHint")} actionLabel={t("common.retry")} onAction={() => void reports.refetch()} />;
  if (!reports.data.length) return <EmptyState title={t("admin.reports.empty")} description={t("admin.reports.emptyHint")} />;
  return (
    <ul className="admin-list">
      {reports.data.map((group) => {
        const busy = resolve.isPending && resolve.variables?.jobId === group.jobId;
        return (
          <li key={group.jobId} className="admin-row admin-row--report">
            <div className="admin-row__main">
              <Link to={`/jobs/${group.jobId}`}><strong>{group.title}</strong></Link>
              <span>{group.company} · {group.source} · {formatDate(group.lastAt)}</span>
              <span className="admin-report__reasons">{group.reasons.map((reason) => t(`report.reasons.${reason}`)).join(", ")}</span>
              {group.comments.length ? <ul className="admin-report__comments">{group.comments.map((comment, index) => <li key={index}>«{comment}»</li>)}</ul> : null}
            </div>
            <Badge tone={group.hidden ? "error" : "warning"}>{group.hidden ? t("admin.reports.autoHidden") : t("admin.reports.count", { count: group.count })}</Badge>
            <div className="admin-row__actions">
              <Button size="sm" variant="danger" isLoading={busy && resolve.variables?.resolution === "hidden"} disabled={busy} onClick={() => resolve.mutate({ jobId: group.jobId, resolution: "hidden" })}><EyeOff size={16} />{t("admin.reports.hide")}</Button>
              <Button size="sm" variant="quiet" isLoading={busy && resolve.variables?.resolution === "kept"} disabled={busy} onClick={() => resolve.mutate({ jobId: group.jobId, resolution: "kept" })}><CheckCircle2 size={16} />{t("admin.reports.keep")}</Button>
            </div>
          </li>
        );
      })}
    </ul>
  );
}

/** Which vacancy sources work: a source with three empty or failed runs in a row is flagged. */
export function SourcesPanel() {
  const { t } = useTranslation();
  const formatDate = useFormatDate();
  const sources = useQuery({ queryKey: ["admin", "sources"], queryFn: growthRepository.listSources, refetchInterval: 60_000 });
  if (sources.isPending) return <Skeleton className="admin-skeleton" />;
  if (sources.isError) return <ErrorState title={t("admin.loadError")} description={t("admin.loadErrorHint")} actionLabel={t("common.retry")} onAction={() => void sources.refetch()} />;
  const broken = sources.data.filter((item) => item.enabled && item.failingStreak >= 3).length;
  return (
    <>
      <p className="admin-sources__summary">{broken ? <><AlertTriangle size={16} aria-hidden="true" />{t("admin.sources.broken", { count: broken })}</> : <><CheckCircle2 size={16} aria-hidden="true" />{t("admin.sources.allOk")}</>}</p>
      <div className="admin-table-wrap">
        <table className="admin-table">
          <thead><tr><th>{t("admin.sources.source")}</th><th>{t("admin.sources.status")}</th><th>{t("admin.sources.lastRun")}</th><th>{t("admin.sources.fetched")}</th><th>{t("admin.sources.listed")}</th></tr></thead>
          <tbody>
            {sources.data.map((item) => {
              const bad = item.enabled && item.failingStreak >= 3;
              return (
                <tr key={item.source} className={bad ? "is-broken" : undefined}>
                  <td><strong>{item.name}</strong><small>{item.source}</small></td>
                  <td>{!item.enabled ? <Badge tone="neutral">{t("admin.sources.disabled")}</Badge> : bad ? <Badge tone="error">{t("admin.sources.failing", { count: item.failingStreak })}</Badge> : <Badge tone="success">{t("admin.sources.ok")}</Badge>}{item.lastError ? <small title={item.lastError}>{item.lastError.slice(0, 80)}</small> : null}</td>
                  <td>{formatDate(item.lastRunAt)}</td>
                  <td>{item.lastFetched} / +{item.lastInserted}</td>
                  <td>{item.listedJobs}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </>
  );
}

/** Puts a vacancy at the top of the feed with a «Топ» badge for a number of days (0 removes it). */
export function PromoteButtons({ jobId }: { jobId: string }) {
  const { t } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const toast = useToast();
  const promote = useMutation({
    mutationFn: (days: number) => growthRepository.promote(jobId, days, session!.csrfToken),
    onSuccess: async (_data, days) => {
      await client.invalidateQueries({ queryKey: ["jobs"] });
      await client.invalidateQueries({ queryKey: ["admin", "audit"] });
      toast.showToast({ title: days ? t("admin.promotion.done", { count: days }) : t("admin.promotion.removed") });
    },
    onError: () => toast.showToast({ tone: "error", title: t("admin.updateError") }),
  });
  return (
    <>
      <Button size="sm" variant="secondary" isLoading={promote.isPending && promote.variables === 7} disabled={promote.isPending} onClick={() => promote.mutate(7)}><Rocket size={16} />{t("admin.promotion.week")}</Button>
      <Button size="sm" variant="quiet" disabled={promote.isPending} onClick={() => promote.mutate(0)}>{t("admin.promotion.remove")}</Button>
    </>
  );
}
