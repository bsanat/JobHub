import { useQuery } from "@tanstack/react-query";
import { EmployerStats } from "../components/growth/EmployerGrowth";
import { ArrowRight, Building2, Plus } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { repositories } from "../api/repositories";
import { useAuth } from "../app/authContext";
import { EmployerJobTable } from "../components/employer/EmployerJobTable";
import { jobUpdatedTime, publicationStatuses } from "../lib/employerVacancies";
import { EmployerWorkspaceLayout } from "../components/employer/EmployerWorkspaceLayout";
import {
  EmptyState,
  ErrorState,
  JobListSkeleton,
} from "../components/ui/Feedback";

export function EmployerPage() {
  const { t } = useTranslation();
  const { session } = useAuth();
  const jobs = useQuery({
    queryKey: ["employer", "jobs", "list", session!.user.id],
    queryFn: () => repositories.employerJobs.list(),
  });
  const applications = useQuery({
    queryKey: ["employer", "applications", session!.user.id, ""],
    queryFn: () => repositories.candidate.listEmployerApplications(""),
  });
  const recentJobs = jobs.data
    ? [...jobs.data]
        .sort((a, b) => jobUpdatedTime(b) - jobUpdatedTime(a))
        .slice(0, 5)
    : [];
  return (
    <EmployerWorkspaceLayout>
      <section
        className="employer-overview"
        aria-labelledby="employer-overview-title"
      >
        <header className="workbench-page-header">
          <div>
            <h1 id="employer-overview-title">{t("employer.overview")}</h1>
            <p>{session!.company?.name}</p>
          </div>
          <Link
            className="ui-button ui-button--primary ui-button--md"
            to="/employer/vacancies/new"
          >
            <Plus size={18} aria-hidden="true" />
            <span>{t("employer.createVacancy")}</span>
          </Link>
        </header>
        {jobs.isSuccess ? (
          <EmployerNextStep
            jobCount={jobs.data.length}
            publishedCount={
              jobs.data.filter((job) => job.publicationStatus === "published").length
            }
            newApplications={
              applications.data?.filter((item) => item.status === "sent").length ?? 0
            }
          />
        ) : null}
        <div
          className="employer-metrics"
          aria-label={t("employer.vacancySummary")}
        >
          {publicationStatuses.map((status) => (
            <Link
              key={status}
              to={`/employer/vacancies?status=${status}`}
              className={`employer-metric employer-metric--${status}`}
            >
              <span>{t(`employer.metrics.${status}`)}</span>
              <strong>
                {jobs.isSuccess
                  ? jobs.data.filter((job) => job.publicationStatus === status)
                      .length
                  : "—"}
              </strong>
            </Link>
          ))}
        </div>
        <section aria-labelledby="recent-vacancies-title">
          <header className="workbench-section-header">
            <h2 id="recent-vacancies-title">{t("employer.recentVacancies")}</h2>
            <Link className="text-link" to="/employer/vacancies">
              {t("employer.allVacancies")}
              <ArrowRight size={17} aria-hidden="true" />
            </Link>
          </header>
          {jobs.isPending ? (
            <JobListSkeleton label={t("employer.loadingVacancies")} />
          ) : null}
          {jobs.isError ? (
            <ErrorState
              title={t("employer.loadErrorTitle")}
              description={t("employer.loadErrorDescription")}
              actionLabel={t("common.retry")}
              onAction={() => void jobs.refetch()}
            />
          ) : null}
          {jobs.isSuccess && !jobs.data.length ? (
            <EmptyState
              title={t("employer.emptyTitle")}
              description={t("employer.emptyDescription")}
              secondary={
                <Link
                  className="ui-button ui-button--primary ui-button--md"
                  to="/employer/vacancies/new"
                >
                  <Plus size={17} />
                  {t("employer.createVacancy")}
                </Link>
              }
            />
          ) : null}
          {jobs.isSuccess && recentJobs.length ? (
            <EmployerJobTable jobs={recentJobs} />
          ) : null}
        </section>
        <div className="employer-company-strip">
          <span className="workbench__avatar" aria-hidden="true">
            <Building2 size={22} />
          </span>
          <div>
            <strong>{session!.company?.name || t("common.notProvided")}</strong>
            <span>{t("companyEdit.title")}</span>
          </div>
          <Link className="text-link" to="/employer/company">
            {t("employer.companySettings")}
            <ArrowRight size={17} aria-hidden="true" />
          </Link>
        </div>
        <EmployerStats />
      </section>
    </EmployerWorkspaceLayout>
  );
}

function EmployerNextStep({
  jobCount,
  publishedCount,
  newApplications,
}: {
  jobCount: number;
  publishedCount: number;
  newApplications: number;
}) {
  const { t } = useTranslation();
  const step = !jobCount
    ? { key: "firstJob", to: "/employer/vacancies/new" }
    : !publishedCount
      ? { key: "publish", to: "/employer/vacancies?status=draft" }
      : newApplications
        ? { key: "review", to: "/employer/applications" }
        : { key: "waiting", to: "/employer/vacancies" };
  return (
    <section className="employer-next" aria-labelledby="employer-next-title">
      <div>
        <p className="employer-next__label">{t("employer.next.label")}</p>
        <h2 id="employer-next-title">
          {t(`employer.next.${step.key}.title`, { count: newApplications })}
        </h2>
        <p>{t(`employer.next.${step.key}.description`)}</p>
      </div>
      <Link className="ui-button ui-button--secondary ui-button--md" to={step.to}>
        {t(`employer.next.${step.key}.action`)}
      </Link>
    </section>
  );
}
