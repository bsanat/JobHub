import { useMutation, useQueryClient } from "@tanstack/react-query";
import { isAxiosError } from "axios";
import { ArrowUp, Check } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { assistantRepository, type HiringAnswer, type HiringDecision, type HiringQuestion, type HiringStep } from "../../api/http/HttpAssistantRepository";
import type { CandidateApplication } from "../../api/models/candidate";
import { repositories } from "../../api/repositories";
import { useAuth } from "../../app/authContext";
import { UserAvatar } from "../candidate/UserAvatar";
import { Button } from "../ui/Button";
import { Drawer } from "../ui/Overlays";
import { useToast } from "../ui/useToast";

type Turn = { id: number; role: "user"; text: string } | { id: number; role: "assistant"; text: string; answer: HiringAnswer };

const steps: HiringStep[] = ["offer", "interview", "contacted", "in_review", "rejected"];
const groups: { id: "fit" | "reserve" | "reject"; steps: HiringStep[] }[] = [
  { id: "fit", steps: ["offer", "interview", "contacted"] },
  { id: "reserve", steps: ["in_review"] },
  { id: "reject", steps: ["rejected"] },
];
const errorKeys: Record<string, string> = {
  AI_NOT_CONFIGURED: "assistant.errors.notConfigured",
  AI_DAILY_LIMIT: "assistant.errors.dailyLimit",
  AI_BUSY: "assistant.errors.busy",
  AI_REFUSED: "assistant.errors.refused",
  AI_NO_CANDIDATES: "hiring.noCandidates",
};
const undecided = (app: CandidateApplication) => ["sent", "viewed", "in_review", "contacted", "interview"].includes(app.status);

/** Chat that proposes a next step per applicant. Nothing changes until the employer confirms. */
export function HiringAssistant({ open, onClose, jobId, vacancies, apps }: {
  open: boolean;
  onClose: () => void;
  jobId: string;
  vacancies: [string, string][];
  apps: CandidateApplication[];
}) {
  const { t, i18n } = useTranslation();
  const { session } = useAuth();
  const [picked, setPicked] = useState("");
  const [text, setText] = useState("");
  const [turns, setTurns] = useState<Turn[]>([]);
  const [exclude, setExclude] = useState<string[]>([]);
  const end = useRef<HTMLDivElement>(null);
  // Without a choice, start with the vacancy that has the most people waiting.
  const waiting = (id: string) => apps.filter((app) => app.jobId === id && undecided(app)).length;
  const current = picked || jobId || [...vacancies].sort((a, b) => waiting(b[0]) - waiting(a[0]))[0]?.[0] || "";

  const ask = useMutation({
    mutationFn: ({ instruction, skip, history }: { instruction: string; skip: string[]; history: HiringQuestion["history"] }) => assistantRepository.hire({
      jobId: current,
      language: i18n.language.startsWith("kk") ? "kk" : "ru",
      instruction,
      history,
      exclude: skip,
    }, session!.csrfToken),
    onMutate: ({ instruction }) => setTurns((list) => [...list, { id: list.length, role: "user", text: instruction }]),
    onSuccess: (answer) => setTurns((list) => [...list, { id: list.length, role: "assistant", text: answer.reply, answer }]),
    // Give the question back so it can be sent again.
    onError: (_, { instruction }) => { setTurns((list) => list.slice(0, -1)); setText(instruction); },
  });
  const code = isAxiosError(ask.error) ? (ask.error.response?.data as { error?: { code?: string } } | undefined)?.error?.code : undefined;

  useEffect(() => { end.current?.scrollIntoView({ block: "end" }); }, [turns.length, ask.isPending, open]);

  const send = (instruction: string, skip = exclude) => {
    if (!instruction.trim() || !current || ask.isPending) return;
    setText("");
    ask.mutate({ instruction: instruction.trim(), skip, history: turns.slice(-6).map(({ role, text: said }) => ({ role, text: said })) });
  };
  const submit = (event: FormEvent) => { event.preventDefault(); send(text); };
  const last = turns.at(-1);
  const left = last?.role === "assistant" ? last.answer.left : 0;

  return (
    <Drawer open={open} title={t("hiring.title")} closeLabel={t("common.close")} onClose={onClose}>
      <div className="hire-chat">
        <select
          className="crm-select"
          aria-label={t("employerApplicants.vacancy")}
          value={current}
          disabled={ask.isPending}
          onChange={(event) => { setPicked(event.target.value); setTurns([]); setExclude([]); ask.reset(); }}
        >
          {vacancies.map(([id, title]) => <option key={id} value={id}>{title} ({waiting(id)})</option>)}
        </select>
        <div className="hire-chat__log" aria-live="polite">
          {!turns.length ? (
            <div className="hire-chat__start">
              <p>{t("hiring.intro")}</p>
              {(["find", "best", "weak"] as const).map((key) => (
                <button key={key} type="button" className="crm-chip" disabled={!waiting(current)} onClick={() => send(t(`hiring.prompts.${key}`))}>{t(`hiring.prompts.${key}`)}</button>
              ))}
              {!waiting(current) ? <p>{t("hiring.noCandidates")}</p> : null}
            </div>
          ) : null}
          {turns.map((turn) => turn.role === "user" ? <p key={turn.id} className="hire-chat__mine">{turn.text}</p> : (
            <div key={turn.id} className="hire-chat__answer">
              <p>{turn.text}</p>
              {groups.map((group) => {
                const decisions = turn.answer.decisions.filter((item) => group.steps.includes(item.step));
                return decisions.length ? <DecisionGroup key={group.id} id={group.id} decisions={decisions} apps={apps} /> : null;
              })}
            </div>
          ))}
          {ask.isPending ? <p className="hire-chat__wait" role="status">{t("hiring.waiting")}</p> : null}
          {ask.isError ? <p className="hire-chat__error" role="alert">{t((code && errorKeys[code]) || "assistant.errors.failed")}</p> : null}
          {left > 0 && last?.role === "assistant" && !ask.isPending ? (
            <button
              type="button"
              className="crm-chip"
              onClick={() => {
                const skip = [...exclude, ...last.answer.compared];
                setExclude(skip);
                send(t("hiring.prompts.find"), skip);
              }}
            >{t("hiring.next", { count: left })}</button>
          ) : null}
          <div ref={end} />
        </div>
        <form className="hire-chat__form" onSubmit={submit}>
          <input value={text} maxLength={500} aria-label={t("hiring.placeholder")} placeholder={t("hiring.placeholder")} onChange={(event) => setText(event.target.value)} />
          <button type="submit" aria-label={t("hiring.send")} disabled={!text.trim() || !current || ask.isPending}><ArrowUp size={18} aria-hidden="true" /></button>
        </form>
        <p className="hire-chat__note">{t("hiring.note")}</p>
      </div>
    </Drawer>
  );
}

function DecisionGroup({ id, decisions, apps }: { id: "fit" | "reserve" | "reject"; decisions: HiringDecision[]; apps: CandidateApplication[] }) {
  const { t } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const toast = useToast();
  const [off, setOff] = useState<string[]>([]);
  const [changed, setChanged] = useState<Record<string, HiringStep>>({});
  const rows = decisions.flatMap((decision) => {
    const app = apps.find((item) => item.id === decision.applicationId);
    if (!app) return [];
    const step = changed[app.id] ?? decision.step;
    return [{ decision, app, step, done: app.status === step || !undecided(app) }];
  });
  const chosen = rows.filter((row) => !row.done && !off.includes(row.app.id));
  const apply = useMutation({
    mutationFn: async (list: typeof chosen) => {
      const results = await Promise.allSettled(list.map((row) => repositories.candidate.updateApplicationStatus(row.app.id, row.step, session!.csrfToken)));
      if (results.some((result) => result.status === "rejected")) throw new Error("some applications were not updated");
    },
    onSuccess: () => toast.showToast({ title: t("employerApplicants.updated") }),
    // Also after a partial failure: saved people then show as done and the rest stay selectable.
    onSettled: () => client.invalidateQueries({ queryKey: ["employer", "applications"] }),
  });

  return (
    <section className={`hire-group hire-group--${id}`}>
      <h3>{t(`hiring.groups.${id}`)} <span>{rows.length}</span></h3>
      <ul>
        {rows.map(({ decision, app, step, done }) => (
          <li key={app.id}>
            <div className="hire-person">
              {done ? <Check size={18} aria-hidden="true" /> : (
                <input
                  type="checkbox"
                  aria-label={app.candidateName}
                  checked={!off.includes(app.id)}
                  disabled={apply.isPending}
                  onChange={() => setOff((list) => list.includes(app.id) ? list.filter((item) => item !== app.id) : [...list, app.id])}
                />
              )}
              <UserAvatar fullName={app.candidateName ?? ""} size="sm" />
              <strong>{app.candidateName}</strong>
              {decision.readable ? <span title={t("hiring.score")}>{decision.score}%</span> : null}
            </div>
            <p>{decision.readable ? decision.reason : t("hiring.unreadable")}</p>
            {done ? <p className="hire-person__done">{t(`applications.statuses.${app.status}`)}</p> : (
              <select className="crm-select" aria-label={t("employerCrm.moveLabel", { name: app.candidateName })} value={step} disabled={apply.isPending} onChange={(event) => setChanged((map) => ({ ...map, [app.id]: event.target.value as HiringStep }))}>
                {steps.map((item) => <option key={item} value={item}>{t(`hiring.steps.${item}`)}</option>)}
              </select>
            )}
          </li>
        ))}
      </ul>
      {apply.isError ? <p className="hire-chat__error" role="alert">{t("employerApplicants.updateError")}</p> : null}
      {chosen.length ? (
        <Button variant="secondary" disabled={apply.isPending} onClick={() => apply.mutate(chosen)}>
          {t(chosen.every((row) => row.step === "rejected") ? "hiring.reject" : "hiring.approve", { count: chosen.length })}
        </Button>
      ) : null}
    </section>
  );
}
