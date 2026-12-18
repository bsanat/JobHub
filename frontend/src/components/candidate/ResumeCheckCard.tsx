import { useMutation } from "@tanstack/react-query";
import { Download, FileSearch } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { assistantRepository, type ResumeCheck } from "../../api/http/HttpAssistantRepository";
import type { CandidateProfile } from "../../api/models/candidate";
import { useAuth } from "../../app/authContext";
import { Button } from "../ui/Button";
import { ProfileAutofill } from "./ProfileAutofill";

interface Props {
  profile?: CandidateProfile;
  instruction: string;
  ready: boolean;
  errorKey: (error: unknown) => string;
  check?: ResumeCheck;
  onCheck: (check: ResumeCheck) => void;
}

/** Marks what to cut (red) and rewrite (yellow) in the uploaded PDF and offers the rewritten resume as a PDF. */
export function ResumeCheckCard({ profile, instruction, ready, errorKey, check, onCheck }: Props) {
  const { t, i18n } = useTranslation();
  const { session } = useAuth();
  const run = useMutation({
    mutationFn: () => assistantRepository.checkResume(i18n.language.startsWith("kk") ? "kk" : "ru", instruction, session!.csrfToken),
    onSuccess: onCheck,
  });
  const hasResume = Boolean(profile?.resume);

  const download = () => {
    // The browser's print dialog saves the sheet as a PDF; its file name comes from the page title.
    const title = document.title;
    document.title = `${t("assistant.resumeCheck.fileName")} — ${profile?.fullName ?? ""}`.trim();
    window.print();
    document.title = title;
  };

  const r = check?.resume;
  const contacts = [profile?.city, profile?.phone, session?.user.email].filter(Boolean).join(" · ");
  const links = [profile?.linkedin, profile?.github, profile?.portfolio, profile?.website].filter(Boolean).map((link) => link!.replace(/^https?:\/\/(www\.)?/, "")).join(" · ");
  const unfilled = r ? /\[[^\]]*\]/.test(JSON.stringify(r)) : false;

  return (
    <section className="assistant-card resume-check" id="resume-check">
      <h2>{t("assistant.resumeCheck.title")}</h2>
      <p className="assistant-note">{t("assistant.resumeCheck.description")}</p>
      {hasResume ? (
        <Button className="resume-check__run" variant="secondary" leadingIcon={<FileSearch size={17} />} isLoading={run.isPending} disabled={!ready} onClick={() => run.mutate()}>
          {run.isPending ? t("assistant.resumeCheck.working") : t("assistant.resumeCheck.run")}
        </Button>
      ) : (
        <p className="assistant-note">
          {t("assistant.resumeCheck.noResume")} <Link to="/resume">{t("assistant.resumeCheck.upload")}</Link>
        </p>
      )}
      {run.isError ? <p className="assistant-error" role="alert">{t(errorKey(run.error))}</p> : null}

      {check && r ? (
        <>
          <div className="resume-check__verdict">
            <strong className="resume-check__score" aria-label={t("assistant.resumeCheck.scoreLabel")}>{check.score}/100</strong>
            <p>{check.verdict}</p>
          </div>
          <ul className="resume-check__legend" aria-label={t("assistant.resumeCheck.legend")}>
            <li className="is-remove">{t("assistant.resumeCheck.remove")}</li>
            <li className="is-weak">{t("assistant.resumeCheck.weak")}</li>
            <li className="is-ok">{t("assistant.resumeCheck.ok")}</li>
          </ul>
          <ol className="resume-check__parts">
            {check.parts.map((part, index) => (
              <li key={index} className={`is-${part.status}`}>
                <span className="resume-check__section">
                  {part.section} · {t(`assistant.resumeCheck.${part.status}`)}
                </span>
                <p className="resume-check__text">{part.text}</p>
                {part.issue ? <p className="resume-check__issue">{part.issue}</p> : null}
                {part.fix ? <p className="resume-check__fix">→ {part.fix}</p> : null}
              </li>
            ))}
          </ol>

          {check.profile && profile ? <ProfileAutofill key={JSON.stringify(check.profile)} profile={profile} draft={check.profile} /> : null}

          <h3>{t("assistant.resumeCheck.newResume")}</h3>
          <p className="assistant-note">{t(unfilled ? "assistant.resumeCheck.fillHint" : "assistant.resumeCheck.editHint")}</p>
          {/* Editable so the person can fill the [X] placeholders before saving the PDF. */}
          <article className="resume-sheet" contentEditable suppressContentEditableWarning spellCheck aria-label={t("assistant.resumeCheck.newResume")}>
            <header>
              <h1>{profile?.fullName}</h1>
              {r.headline ? <p className="resume-sheet__headline">{r.headline}</p> : null}
              {contacts ? <p className="resume-sheet__contacts">{contacts}</p> : null}
              {links ? <p className="resume-sheet__contacts">{links}</p> : null}
            </header>
            {r.summary ? <section><h2>{t("assistant.resumeCheck.summary")}</h2><p>{r.summary}</p></section> : null}
            {r.experience.length ? (
              <section>
                <h2>{t("assistant.resumeCheck.experience")}</h2>
                {r.experience.map((job, index) => (
                  <div key={index} className="resume-sheet__job">
                    <p><strong>{[job.position, job.company].filter(Boolean).join(" — ")}</strong>{job.period ? <span> · {job.period}</span> : null}</p>
                    {job.bullets.length ? <ul>{job.bullets.map((b, i) => <li key={i}>{b}</li>)}</ul> : null}
                  </div>
                ))}
              </section>
            ) : null}
            {r.education.length ? (
              <section>
                <h2>{t("assistant.resumeCheck.education")}</h2>
                {r.education.map((e, index) => <p key={index}>{[e.institution, e.degree, e.period].filter(Boolean).join(", ")}</p>)}
              </section>
            ) : null}
            {r.skills.length ? <section><h2>{t("assistant.resumeCheck.skills")}</h2><p>{r.skills.join(", ")}</p></section> : null}
            {r.languages.length ? <section><h2>{t("assistant.resumeCheck.languages")}</h2><p>{r.languages.join(", ")}</p></section> : null}
            {r.extra.length ? <section><h2>{t("assistant.resumeCheck.extra")}</h2><ul>{r.extra.map((x, i) => <li key={i}>{x}</li>)}</ul></section> : null}
          </article>
          <Button leadingIcon={<Download size={17} />} onClick={download}>{t("assistant.resumeCheck.download")}</Button>
        </>
      ) : null}
    </section>
  );
}
