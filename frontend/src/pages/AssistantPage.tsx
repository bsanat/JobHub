import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { isAxiosError } from "axios";
import { Check, ExternalLink, FileSearch } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { assistantRepository, type AssistantResult, type AssistantSuggestion, type HistoryResult, type ResumeCheck } from "../api/http/HttpAssistantRepository";
import type { CandidateProfile, CandidateProfileInput } from "../api/models/candidate";
import { repositories } from "../api/repositories";
import { useAuth } from "../app/authContext";
import { CandidateWorkspaceLayout } from "../components/candidate/CandidateWorkspaceLayout";
import { AssistantHistory } from "../components/candidate/AssistantHistory";
import { ResumeCheckCard } from "../components/candidate/ResumeCheckCard";
import { Button } from "../components/ui/Button";
import { ErrorState, Skeleton } from "../components/ui/Feedback";
import { Textarea } from "../components/ui/FormControls";
import { useToast } from "../components/ui/useToast";
import "../styles/assistant.css";

const errorKeys: Record<string, string> = {
  AI_NOT_CONFIGURED: "assistant.errors.notConfigured",
  AI_DAILY_LIMIT: "assistant.errors.dailyLimit",
  AI_BUSY: "assistant.errors.busy",
  AI_REFUSED: "assistant.errors.refused",
  AI_PROFILE_EMPTY: "assistant.errors.profileEmpty",
  AI_RESUME_REQUIRED: "assistant.errors.resumeRequired",
  AI_BAD_RESUME: "assistant.errors.badResume",
};

function errorKey(error: unknown) {
  const code = isAxiosError(error) ? (error.response?.data as { error?: { code?: string } } | undefined)?.error?.code : undefined;
  return (code && errorKeys[code]) || "assistant.errors.failed";
}

/** The current text of the field a suggestion would replace. */
function currentValue(profile: CandidateProfile, s: AssistantSuggestion) {
  const job = profile.workExperience[s.experience];
  switch (s.field) {
    case "about": return profile.about ?? "";
    case "desired_position": return profile.desiredPosition ?? "";
    case "current_position": return profile.currentPosition ?? "";
    case "experience_description": return job?.description ?? "";
    case "experience_achievements": return job?.achievements ?? "";
    default: return "";
  }
}

function applySuggestion(profile: CandidateProfile, s: AssistantSuggestion): CandidateProfileInput {
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  const { userId, resume, completion, ...input } = profile;
  const next: CandidateProfileInput = { ...input, skills: [...input.skills], workExperience: input.workExperience.map((w) => ({ ...w })) };
  const job = next.workExperience[s.experience];
  switch (s.field) {
    case "about": next.about = s.value; break;
    case "desired_position": next.desiredPosition = s.value; break;
    case "current_position": next.currentPosition = s.value; break;
    case "add_skill":
      if (!next.skills.some((skill) => skill.toLowerCase() === s.value.toLowerCase())) next.skills.push(s.value);
      break;
    case "experience_description": if (job) job.description = s.value; break;
    case "experience_achievements": if (job) job.achievements = s.value; break;
  }
  return next;
}

export function AssistantPage() {
  const { t, i18n } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const toast = useToast();
  const [instruction, setInstruction] = useState("");
  const [result, setResult] = useState<AssistantResult>();
  const [check, setCheck] = useState<ResumeCheck>();
  const [applied, setApplied] = useState<number[]>([]);
  const [drafts, setDrafts] = useState<Record<number, string>>({});
  const status = useQuery({ queryKey: ["assistant-status"], queryFn: () => assistantRepository.status() });
  const profile = useQuery({ queryKey: ["candidate-profile"], queryFn: () => repositories.candidate.getProfile() });
  // One button: the resume check reads the PDF, fills the profile and marks what to rewrite.
  const run = useMutation({
    mutationFn: () => assistantRepository.checkResume(i18n.language.startsWith("kk") ? "kk" : "ru", instruction, session!.csrfToken),
    onSuccess: (data) => {
      setResult(undefined);
      setCheck(data);
      client.setQueryData(["assistant-status"], { ...status.data, remaining: data.remaining });
      void client.invalidateQueries({ queryKey: ["assistant-history"] });
      setTimeout(() => document.getElementById("resume-check")?.scrollIntoView({ behavior: "smooth", block: "start" }), 50);
    },
  });
  function showReview(data: AssistantResult) {
    setResult(data);
    setApplied([]);
    setDrafts({});
  }
  function openHistory(item: HistoryResult) {
    // Older entries are profile reviews from before the single check.
    if (item.kind === "review") { setCheck(undefined); showReview(item.result); }
    else { setResult(undefined); setCheck(item.result); }
    // Wait for the opened answer to render, then bring it into view.
    setTimeout(() => document.getElementById(item.kind === "review" ? "assistant-review" : "resume-check")?.scrollIntoView({ behavior: "smooth", block: "start" }), 50);
  }
  const apply = useMutation({
    mutationFn: async (index: number) => {
      const fresh = await repositories.candidate.getProfile();
      const suggestion = result!.suggestions[index];
      return repositories.candidate.updateProfile(applySuggestion(fresh, { ...suggestion, value: (drafts[index] ?? suggestion.value).trim() }), session!.csrfToken);
    },
    onSuccess: (updated, index) => {
      client.setQueryData(["candidate-profile"], updated);
      setApplied((list) => [...list, index]);
      toast.showToast({ title: t("assistant.applied") });
    },
    onError: () => toast.showToast({ tone: "error", title: t("assistant.applyError") }),
  });

  const remaining = status.data?.remaining ?? 0;
  const hasResume = Boolean(profile.data?.resume);
  const ready = status.data?.configured && remaining > 0 && hasResume;

  return (
    <CandidateWorkspaceLayout>
      <header className="workbench-page-header">
        <div>
          <h1>{t("assistant.title")}</h1>
          <p>{t("assistant.description")}</p>
        </div>
      </header>

      {status.isLoading ? (
        <Skeleton className="assistant-skeleton" />
      ) : status.isError ? (
        <ErrorState title={t("assistant.errors.failed")} description={t("profile.loadErrorDescription")} actionLabel={t("common.retry")} onAction={() => void status.refetch()} />
      ) : !status.data?.configured ? (
        <p className="assistant-note">{t("assistant.errors.notConfigured")}</p>
      ) : (
        <section className="assistant-ask" aria-label={t("assistant.title")}>
          <Textarea
            label={t("assistant.instructionLabel")}
            hint={t("assistant.instructionHint")}
            value={instruction}
            maxLength={500}
            rows={3}
            onChange={(event) => setInstruction(event.target.value)}
          />
          <div className="assistant-ask__row">
            <Button leadingIcon={<FileSearch size={17} />} isLoading={run.isPending} disabled={!ready} onClick={() => run.mutate()}>
              {run.isPending ? t("assistant.resumeCheck.working") : t("assistant.resumeCheck.run")}
            </Button>
            <span className="assistant-ask__left">{t("assistant.remaining", { count: remaining, limit: status.data.dailyLimit })}</span>
          </div>
          <p className="assistant-privacy">{t("assistant.privacy")}</p>
          {profile.data && !hasResume ? (
            <p className="assistant-note">
              {t("assistant.resumeCheck.noResume")} <Link to="/resume">{t("assistant.resumeCheck.upload")}</Link>
            </p>
          ) : null}
          {run.isError ? <p className="assistant-error" role="alert">{t(errorKey(run.error))}</p> : null}
        </section>
      )}

      {check ? <ResumeCheckCard profile={profile.data} check={check} /> : null}

      {result ? (
        <div className="assistant-result" id="assistant-review">
          <section className="assistant-card">
            <h2>{t("assistant.summary")}</h2>
            <p>{result.summary}</p>
            {result.strengths.length ? (
              <>
                <h3>{t("assistant.strengths")}</h3>
                <ul className="assistant-list">{result.strengths.map((item) => <li key={item}>{item}</li>)}</ul>
              </>
            ) : null}
            {result.missingSkills.length ? (
              <>
                <h3>{t("assistant.missingSkills")}</h3>
                <div className="assistant-chips">{result.missingSkills.map((skill) => <span key={skill}>{skill}</span>)}</div>
              </>
            ) : null}
          </section>

          <section className="assistant-card">
            <h2>{t("assistant.matches")}</h2>
            {result.matches.length ? (
              <ul className="assistant-matches">
                {result.matches.map((match) => (
                  <li key={match.job.id}>
                    <Link to={`/jobs/${match.job.id}`} className="assistant-match__title">
                      {match.job.title} <ExternalLink size={14} aria-hidden="true" />
                    </Link>
                    <span className="assistant-match__meta">{[match.job.company, match.job.city, match.job.salary].filter(Boolean).join(" · ")}</span>
                    <p>{match.reason}</p>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="assistant-note">{t("assistant.noMatches")}</p>
            )}
          </section>

          <section className="assistant-card">
            <h2>{t("assistant.suggestions")}</h2>
            {result.suggestions.length && profile.data ? (
              <ul className="assistant-suggestions">
                {result.suggestions.map((s, index) => {
                  const before = currentValue(profile.data!, s);
                  const done = applied.includes(index);
                  const job = profile.data!.workExperience[s.experience];
                  const value = drafts[index] ?? s.value;
                  // The model leaves [X] where only the person knows the real figure.
                  const unfilled = /\[[^\]]*\]/.test(value);
                  return (
                    <li key={`${s.field}-${index}`}>
                      <div className="assistant-suggestion__head">
                        <strong>{s.title}</strong>
                        <span>{t(`assistant.fields.${s.field}`)}{job ? ` · ${job.position}, ${job.company}` : ""}</span>
                      </div>
                      <p className="assistant-suggestion__reason">{s.reason}</p>
                      {before && !done ? (
                        <div className="assistant-diff assistant-diff--before">
                          <span>{t("assistant.before")}</span>
                          <p>{before}</p>
                        </div>
                      ) : null}
                      {done ? (
                        <div className="assistant-diff assistant-diff--after">
                          <span>{t("assistant.after")}</span>
                          <p>{value}</p>
                        </div>
                      ) : (
                        <Textarea
                          label={t("assistant.after")}
                          hint={unfilled ? t("assistant.fillPlaceholder") : t("assistant.editHint")}
                          value={value}
                          rows={s.field === "about" || s.field.startsWith("experience_") ? 5 : 1}
                          maxLength={3000}
                          onChange={(event) => setDrafts((list) => ({ ...list, [index]: event.target.value }))}
                        />
                      )}
                      <Button
                        size="sm"
                        variant={done ? "success" : "primary"}
                        leadingIcon={done ? <Check size={16} /> : undefined}
                        disabled={done || apply.isPending || unfilled || !value.trim()}
                        isLoading={apply.isPending && apply.variables === index}
                        onClick={() => apply.mutate(index)}
                      >
                        {done ? t("assistant.appliedButton") : t("assistant.apply")}
                      </Button>
                    </li>
                  );
                })}
              </ul>
            ) : (
              <p className="assistant-note">{t("assistant.noSuggestions")}</p>
            )}
          </section>
        </div>
      ) : null}
      {status.data?.configured ? <AssistantHistory onOpen={openHistory} /> : null}
    </CandidateWorkspaceLayout>
  );
}
