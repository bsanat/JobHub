import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Clock3, Columns3, Download, FileText, List, RefreshCw, Search } from "lucide-react";
import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router-dom";
import type { ApplicationStatus, CandidateApplication } from "../api/models/candidate";
import { repositories } from "../api/repositories";
import { useAuth } from "../app/authContext";
import { UserAvatar } from "../components/candidate/UserAvatar";
import { EmployerWorkspaceLayout } from "../components/employer/EmployerWorkspaceLayout";
import { HiringAssistant } from "../components/employer/HiringAssistant";
import { Button, IconButton } from "../components/ui/Button";
import { EmptyState, ErrorState, JobListSkeleton } from "../components/ui/Feedback";
import { Drawer } from "../components/ui/Overlays";
import { useToast } from "../components/ui/useToast";
import { formatDate } from "../lib/formatDate";

type EmployerStatus = Exclude<ApplicationStatus, "sent" | "withdrawn">;
type StageId = "new" | "in_review" | "contacted" | "interview" | "offer" | "closed";

/** `target` is the status a candidate gets when moved into the stage. */
const stages: { id: StageId; statuses: ApplicationStatus[]; target: EmployerStatus }[] = [
  { id: "new", statuses: ["sent", "viewed"], target: "viewed" },
  { id: "in_review", statuses: ["in_review"], target: "in_review" },
  { id: "contacted", statuses: ["contacted"], target: "contacted" },
  { id: "interview", statuses: ["interview"], target: "interview" },
  { id: "offer", statuses: ["offer"], target: "offer" },
  { id: "closed", statuses: ["rejected", "withdrawn"], target: "rejected" },
];
const stageOf = (status: ApplicationStatus) => stages.find((stage) => stage.statuses.includes(status)) ?? stages[0];

export function EmployerApplicantsPage() {
  const { jobId = "" } = useParams();
  const { t, i18n } = useTranslation();
  const { session } = useAuth();
  const navigate = useNavigate();
  const client = useQueryClient();
  const toast = useToast();
  const [view, setView] = useState<"board" | "list">(() => window.matchMedia("(max-width: 48rem)").matches ? "list" : "board");
  const [search, setSearch] = useState("");
  const [sort, setSort] = useState<"newest" | "waiting">("newest");
  const [tab, setTab] = useState<StageId>("new");
  const [openId, setOpenId] = useState("");
  const [dragId, setDragId] = useState("");
  const [dropStage, setDropStage] = useState("");
  const [assistantOpen, setAssistantOpen] = useState(false);
  const close = useCallback(() => setOpenId(""), []);
  const closeAssistant = useCallback(() => setAssistantOpen(false), []);

  const queryKey = ["employer", "applications", session?.user.id, ""];
  const apps = useQuery({
    queryKey,
    queryFn: () => repositories.candidate.listEmployerApplications(),
    enabled: session?.user.role === "employer",
    refetchInterval: 30_000,
  });
  const update = useMutation({
    mutationFn: ({ id, status }: { id: string; status: EmployerStatus; silent?: boolean }) =>
      repositories.candidate.updateApplicationStatus(id, status, session!.csrfToken),
    onMutate: async ({ id, status }) => {
      await client.cancelQueries({ queryKey });
      const previous = client.getQueryData<CandidateApplication[]>(queryKey)?.find((app) => app.id === id);
      const latestStatusAt = new Date().toISOString();
      client.setQueryData<CandidateApplication[]>(queryKey, (items) => items?.map((app) => app.id === id ? { ...app, status, latestStatusAt } : app));
      return { previous };
    },
    onSuccess: (_, { silent }) => {
      if (!silent) toast.showToast({ title: t("employerApplicants.updated") });
    },
    onError: (_, { id }, context) => {
      const previous = context?.previous;
      if (previous) client.setQueryData<CandidateApplication[]>(queryKey, (items) => items?.map((app) => app.id === id ? previous : app));
      toast.showToast({ tone: "error", title: t("employerApplicants.updateError") });
    },
    onSettled: () => client.invalidateQueries({ queryKey: ["employer", "applications"] }),
  });

  const move = (app: CandidateApplication, stageId: string) => {
    const stage = stages.find((item) => item.id === stageId);
    if (!stage || app.status === "withdrawn" || stageOf(app.status).id === stage.id) return;
    update.mutate({ id: app.id, status: stage.target });
  };
  const markViewed = (app: CandidateApplication) => {
    if (app.status === "sent") update.mutate({ id: app.id, status: "viewed", silent: true });
  };
  const open = (app: CandidateApplication) => {
    setOpenId(app.id);
    markViewed(app);
  };
  const loadResume = async (app: CandidateApplication, mode: "open" | "download") => {
    // The tab must open during the click, or the browser blocks it as a popup.
    const target = mode === "open" ? window.open("", "_blank") : null;
    markViewed(app);
    try {
      const url = URL.createObjectURL(await repositories.candidate.downloadApplicationResume(app.id));
      if (target) target.location.href = url;
      else {
        const link = document.createElement("a");
        link.href = url;
        link.download = app.resume.originalFilename;
        link.click();
      }
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
    } catch {
      target?.close();
      toast.showToast({ tone: "error", title: t("employerApplicants.resumeError") });
    }
  };

  const all = apps.data ?? [];
  const vacancies = new Map(all.map((app) => [app.jobId, app.jobTitle || t("employerApplicants.vacancy")]));
  if (jobId && !vacancies.has(jobId)) vacancies.set(jobId, t("employerApplicants.vacancy"));
  const needle = search.trim().toLocaleLowerCase();
  const scoped = all.filter((app) => !jobId || app.jobId === jobId);
  const visible = scoped
    .filter((app) => !needle || [app.candidateName, app.candidatePosition, app.jobTitle].some((value) => value?.toLocaleLowerCase().includes(needle)))
    .sort((a, b) => sort === "newest" ? Date.parse(b.createdAt) - Date.parse(a.createdAt) : Date.parse(a.latestStatusAt) - Date.parse(b.latestStatusAt));
  const inStage = (id: StageId) => visible.filter((app) => stageOf(app.status).id === id);
  const selected = all.find((app) => app.id === openId);

  const age = (value: string) => {
    const minutes = Math.max(0, Math.floor((apps.dataUpdatedAt - Date.parse(value)) / 60_000));
    if (minutes < 60) return t("employerCrm.minutes", { value: minutes });
    if (minutes < 1440) return t("employerCrm.hours", { value: Math.floor(minutes / 60) });
    return t("employerCrm.days", { value: Math.floor(minutes / 1440) });
  };
  const stageSelect = (app: CandidateApplication) => app.status === "withdrawn" ? (
    <span className="crm-withdrawn">{t("applications.statuses.withdrawn")}</span>
  ) : (
    <select className="crm-select" aria-label={t("employerCrm.moveLabel", { name: app.candidateName })} value={stageOf(app.status).id} onChange={(event) => move(app, event.target.value)}>
      {stages.map((stage) => <option key={stage.id} value={stage.id}>{t(`employerCrm.stages.${stage.id}`)}</option>)}
    </select>
  );
  const nameButton = (app: CandidateApplication) => (
    <button type="button" className="crm-name" onClick={() => open(app)}>
      {app.candidateName}
      {app.status === "sent" ? <span className="crm-unread">{t("employerCrm.unread")}</span> : null}
    </button>
  );
  const resumeButton = (app: CandidateApplication) => (
    <button type="button" className="crm-chip" onClick={() => void loadResume(app, "open")}>
      <FileText size={15} aria-hidden="true" />{t("employerCrm.resume")}
    </button>
  );

  return (
    <EmployerWorkspaceLayout wide>
      <section className="crm">
        <header className="crm-header">
          <h1>{t("employerApplicants.title")}</h1>
          <label className="vacancy-search crm-search">
            <span className="visually-hidden">{t("employerCrm.search")}</span>
            <Search size={18} aria-hidden="true" />
            <input type="search" value={search} placeholder={t("employerCrm.search")} onChange={(event) => setSearch(event.target.value)} />
          </label>
          <IconButton label={t("employerApplicants.refresh")} icon={<RefreshCw size={18} />} variant="quiet" disabled={apps.isFetching} onClick={() => void apps.refetch()} />
        </header>
        <div className="crm-toolbar">
          <select className="crm-select" aria-label={t("employerApplicants.vacancy")} value={jobId} onChange={(event) => void navigate(event.target.value ? `/employer/vacancies/${event.target.value}/applicants` : "/employer/applications")}>
            <option value="">{t("employer.allVacancies")}</option>
            {[...vacancies].map(([id, title]) => <option key={id} value={id}>{title}</option>)}
          </select>
          <select className="crm-select" aria-label={t("jobs.sortLabel")} value={sort} onChange={(event) => setSort(event.target.value as typeof sort)}>
            <option value="newest">{t("employerCrm.sortNewest")}</option>
            <option value="waiting">{t("employerCrm.sortWaiting")}</option>
          </select>
          <button type="button" className="crm-chip crm-assistant" disabled={!all.length} onClick={() => setAssistantOpen(true)}><Bot size={18} aria-hidden="true" />{t("hiring.title")}</button>
          <div className="crm-view" role="group" aria-label={t("employerCrm.view")}>
            <button type="button" aria-pressed={view === "board"} onClick={() => setView("board")}><Columns3 size={17} aria-hidden="true" />{t("employerCrm.board")}</button>
            <button type="button" aria-pressed={view === "list"} onClick={() => setView("list")}><List size={17} aria-hidden="true" />{t("employerCrm.list")}</button>
          </div>
        </div>

        {apps.isPending ? <JobListSkeleton label={t("employerApplicants.loading")} /> : null}
        {apps.isError ? (
          <ErrorState title={t("employerApplicants.loadErrorTitle")} description={t("employerApplicants.loadErrorDescription")} actionLabel={t("common.retry")} onAction={() => void apps.refetch()} />
        ) : null}
        {apps.isSuccess && !scoped.length ? (
          <EmptyState title={t("employerApplicants.emptyTitle")} description={t(jobId ? "employerApplicants.emptyDescription" : "employerApplicants.emptyAllDescription")} />
        ) : null}

        {scoped.length && view === "board" ? (
          <div className="crm-board">
            {stages.map((stage) => {
              const items = inStage(stage.id);
              return (
                <section
                  key={stage.id}
                  className={`crm-column crm-stage--${stage.id}${dropStage === stage.id ? " is-over" : ""}`}
                  aria-labelledby={`crm-${stage.id}`}
                  onDragOver={(event) => { if (dragId) { event.preventDefault(); setDropStage(stage.id); } }}
                  onDragLeave={(event) => { if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDropStage(""); }}
                  onDrop={(event) => {
                    event.preventDefault();
                    const app = all.find((item) => item.id === dragId);
                    if (app) move(app, stage.id);
                    setDragId("");
                    setDropStage("");
                  }}
                >
                  <header><h2 id={`crm-${stage.id}`}>{t(`employerCrm.stages.${stage.id}`)}</h2><span>{items.length}</span></header>
                  <div className="crm-column__items">
                    {items.map((app) => (
                      <article
                        key={app.id}
                        className={`crm-card${dragId === app.id ? " is-dragging" : ""}`}
                        draggable={app.status !== "withdrawn"}
                        onDragStart={(event) => { event.dataTransfer.effectAllowed = "move"; event.dataTransfer.setData("text/plain", app.id); setDragId(app.id); }}
                        onDragEnd={() => { setDragId(""); setDropStage(""); }}
                      >
                        <div className="crm-card__person">
                          <UserAvatar fullName={app.candidateName ?? ""} size="sm" />
                          <div>{nameButton(app)}{app.candidatePosition ? <p>{app.candidatePosition}</p> : null}</div>
                        </div>
                        <p className="crm-card__job">{app.jobTitle}</p>
                        <div className="crm-card__row">
                          {resumeButton(app)}
                          <span className="crm-age" title={t("employerCrm.inStage")}><Clock3 size={14} aria-hidden="true" /><span className="visually-hidden">{t("employerCrm.inStage")}</span>{age(app.latestStatusAt)}</span>
                        </div>
                        {stageSelect(app)}
                      </article>
                    ))}
                    {!items.length ? <p className="crm-column__empty">{t("employerCrm.emptyStage")}</p> : null}
                  </div>
                </section>
              );
            })}
          </div>
        ) : null}

        {scoped.length && view === "list" ? (
          <div className="crm-list">
            <div className="crm-tabs" role="group" aria-label={t("employerApplicants.changeStatus")}>
              {stages.map((stage) => (
                <button key={stage.id} type="button" aria-pressed={tab === stage.id} onClick={() => setTab(stage.id)}>
                  {t(`employerCrm.stages.${stage.id}`)}<span>{inStage(stage.id).length}</span>
                </button>
              ))}
            </div>
            {inStage(tab).length ? (
              <table>
                <thead><tr><th>{t("employerCrm.candidate")}</th><th>{t("employerApplicants.vacancy")}</th><th>{t("employerCrm.inStage")}</th><th>{t("employerCrm.resume")}</th><th>{t("employerCrm.stage")}</th></tr></thead>
                <tbody>
                  {inStage(tab).map((app) => (
                    <tr key={app.id}>
                      <td><div className="crm-card__person"><UserAvatar fullName={app.candidateName ?? ""} size="sm" /><div>{nameButton(app)}{app.candidatePosition ? <p>{app.candidatePosition}</p> : null}</div></div></td>
                      <td>{app.jobTitle}</td>
                      <td>{age(app.latestStatusAt)}</td>
                      <td>{resumeButton(app)}</td>
                      <td>{stageSelect(app)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            ) : <p className="crm-column__empty">{t("employerCrm.emptyStage")}</p>}
          </div>
        ) : null}
      </section>

      <Drawer
        open={Boolean(selected)}
        title={selected?.candidateName ?? ""}
        description={selected?.candidatePosition}
        closeLabel={t("common.close")}
        onClose={close}
        footer={selected ? stageSelect(selected) : undefined}
      >
        {selected ? (
          <div className="crm-details">
            <dl>
              <div><dt>{t("employerApplicants.vacancy")}</dt><dd><Link className="text-link" to={`/employer/vacancies/${selected.jobId}/applicants`} onClick={close}>{selected.jobTitle}</Link></dd></div>
              <div><dt>{t("employerCrm.appliedAt")}</dt><dd>{formatDate(selected.createdAt, i18n.language, { time: true })}</dd></div>
              <div><dt>{t("employerCrm.inStage")}</dt><dd>{age(selected.latestStatusAt)}</dd></div>
            </dl>
            <h3>{t("employerApplicants.message")}</h3>
            <p className="crm-details__message">{selected.message || t("employerApplicants.noMessage")}</p>
            <h3>{t("employerCrm.resume")}</h3>
            <p className="crm-details__file">{selected.resume.originalFilename}</p>
            <div className="crm-details__actions">
              <Button leadingIcon={<FileText size={17} />} onClick={() => void loadResume(selected, "open")}>{t("employerCrm.openResume")}</Button>
              <Button variant="secondary" leadingIcon={<Download size={17} />} onClick={() => void loadResume(selected, "download")}>{t("employerCrm.download")}</Button>
            </div>
          </div>
        ) : null}
      </Drawer>
      <HiringAssistant open={assistantOpen} onClose={closeAssistant} jobId={jobId} vacancies={[...vacancies]} apps={all} />
    </EmployerWorkspaceLayout>
  );
}
