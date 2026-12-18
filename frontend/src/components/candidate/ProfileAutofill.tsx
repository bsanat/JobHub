import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, UserRoundPen } from "lucide-react";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import type { ProfileDraft } from "../../api/http/HttpAssistantRepository";
import type { CandidateProfile, CandidateProfileInput } from "../../api/models/candidate";
import { repositories } from "../../api/repositories";
import { useAuth } from "../../app/authContext";
import { cityName } from "../../lib/cities";
import { Button } from "../ui/Button";
import { useToast } from "../ui/useToast";

type Scalar = "cityId" | "phone" | "birthDate" | "currentPosition" | "desiredPosition" | "yearsExperience" | "experienceLevel" | "about" | "github" | "linkedin" | "portfolio" | "website";
type List = "skills" | "certifications" | "languages" | "workExperience" | "education";
const scalars: Scalar[] = ["cityId", "phone", "birthDate", "currentPosition", "desiredPosition", "yearsExperience", "experienceLevel", "about", "github", "linkedin", "portfolio", "website"];
const lists: List[] = ["skills", "certifications", "languages", "workExperience", "education"];

const labels: Partial<Record<Scalar | List, string>> = {
  cityId: "profile.fields.city",
  languages: "profile.sections.languages",
  workExperience: "profile.sections.experience",
  education: "profile.sections.education",
};

const lower = (value: string) => value.trim().toLowerCase();

/** Items of a list field that the profile does not have yet, matched by name. */
function newItems(profile: CandidateProfile, draft: CandidateProfile, field: List): unknown[] {
  switch (field) {
    case "skills":
    case "certifications": {
      const have = new Set(profile[field].map(lower));
      return draft[field].filter((item) => !have.has(lower(item)));
    }
    case "languages": {
      const have = new Set(profile.languages.map((l) => lower(l.language)));
      return draft.languages.filter((l) => !have.has(lower(l.language)));
    }
    case "workExperience": {
      const have = new Set(profile.workExperience.map((w) => lower(`${w.company}|${w.position}`)));
      return draft.workExperience.filter((w) => !have.has(lower(`${w.company}|${w.position}`)));
    }
    case "education": {
      const have = new Set(profile.education.map((e) => lower(e.institution)));
      return draft.education.filter((e) => !have.has(lower(e.institution)));
    }
  }
}

interface Row { key: Scalar | List; current: string; next: string; fresh: boolean }

/** Shows what the resume would fill in the profile; the person ticks what to save. */
export function ProfileAutofill({ profile, draft }: { profile: CandidateProfile; draft: ProfileDraft }) {
  const { t, i18n } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const toast = useToast();
  const d = draft.fields;

  const show = (field: Scalar, value: CandidateProfile[Scalar]): string => {
    if (value === undefined || value === "") return "";
    if (field === "cityId") return cityName(String(value), i18n.language) || String(value);
    if (field === "experienceLevel") return t(`profile.experienceLevels.${value}`);
    return String(value);
  };
  const showItem = (field: List, item: unknown): string => {
    if (typeof item === "string") return item;
    if (field === "languages") { const l = item as CandidateProfile["languages"][number]; return `${l.language} (${l.proficiency})`; }
    if (field === "workExperience") { const w = item as CandidateProfile["workExperience"][number]; return `${w.position}, ${w.company} · ${w.startDate.slice(0, 7)} — ${w.isCurrent ? t("profile.fields.currentJob") : (w.endDate ?? "").slice(0, 7)}`; }
    const e = item as CandidateProfile["education"][number];
    return [e.institution, e.degree, e.fieldOfStudy, e.graduationYear].filter(Boolean).join(", ");
  };

  const rows = useMemo<Row[]>(() => {
    const out: Row[] = [];
    for (const field of scalars) {
      const next = show(field, d[field]);
      const current = show(field, profile[field]);
      if (next && next !== current) out.push({ key: field, current, next, fresh: !current });
    }
    for (const field of lists) {
      const items = newItems(profile, d, field);
      if (items.length) out.push({ key: field, current: "", next: items.map((item) => showItem(field, item)).join("\n"), fresh: true });
    }
    return out;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [profile, d, i18n.language]);

  // Empty fields are ticked; replacing something the person already wrote is their call.
  const [picked, setPicked] = useState<Record<string, boolean>>(() => Object.fromEntries(rows.map((r) => [r.key, r.fresh])));
  const [done, setDone] = useState(false);

  const save = useMutation({
    mutationFn: async () => {
      const fresh = await repositories.candidate.getProfile();
      // eslint-disable-next-line @typescript-eslint/no-unused-vars
      const { userId, resume, completion, ...input } = fresh;
      const next: CandidateProfileInput = { ...input };
      const chosen = (key: string) => picked[key] ?? false;
      for (const field of scalars) {
        if (!chosen(field) || d[field] === undefined || d[field] === "") continue;
        if (field === "cityId") { next.cityId = d.cityId; next.city = d.city; continue; }
        (next as Record<string, unknown>)[field] = d[field];
      }
      if (chosen("skills")) next.skills = [...fresh.skills, ...(newItems(fresh, d, "skills") as string[])];
      if (chosen("certifications")) next.certifications = [...fresh.certifications, ...(newItems(fresh, d, "certifications") as string[])];
      if (chosen("languages")) next.languages = [...fresh.languages, ...(newItems(fresh, d, "languages") as CandidateProfile["languages"])];
      if (chosen("workExperience")) next.workExperience = [...fresh.workExperience, ...(newItems(fresh, d, "workExperience") as CandidateProfile["workExperience"])];
      if (chosen("education")) next.education = [...fresh.education, ...(newItems(fresh, d, "education") as CandidateProfile["education"])];
      return repositories.candidate.updateProfile(next, session!.csrfToken);
    },
    onSuccess: (updated) => {
      client.setQueryData(["candidate-profile"], updated);
      setDone(true);
      toast.showToast({ title: t("assistant.autofill.saved") });
    },
    onError: () => toast.showToast({ tone: "error", title: t("assistant.autofill.error") }),
  });

  const count = rows.filter((r) => picked[r.key]).length;

  return (
    <section className="profile-autofill">
      <h3>{t("assistant.autofill.title")}</h3>
      {done ? (
        <p className="profile-autofill__done"><Check size={16} aria-hidden="true" /> {t("assistant.autofill.done")} <Link to="/profile">{t("assistant.autofill.open")}</Link></p>
      ) : rows.length === 0 ? (
        <p className="assistant-note">{t("assistant.autofill.nothing")}</p>
      ) : (
        <>
          <p className="assistant-note">{t("assistant.autofill.hint")}</p>
          <ul className="profile-autofill__rows">
            {rows.map((row) => (
              <li key={row.key}>
                <label>
                  <input type="checkbox" checked={picked[row.key] ?? false} onChange={(event) => setPicked((p) => ({ ...p, [row.key]: event.target.checked }))} />
                  <strong>{t(labels[row.key] ?? `profile.fields.${row.key}`)}</strong>
                  {lists.includes(row.key as List) ? <span className="profile-autofill__tag">{t("assistant.autofill.add")}</span> : null}
                </label>
                {row.current ? <p className="profile-autofill__current">{row.current}</p> : null}
                <p className="profile-autofill__next">{row.next}</p>
              </li>
            ))}
          </ul>
          {draft.skipped ? <p className="assistant-note">{t("assistant.autofill.skipped", { count: draft.skipped })}</p> : null}
          <p className="assistant-note">{t("assistant.autofill.privacy")}</p>
          <Button leadingIcon={<UserRoundPen size={17} />} isLoading={save.isPending} disabled={!count} onClick={() => save.mutate()}>
            {t("assistant.autofill.apply", { count })}
          </Button>
        </>
      )}
    </section>
  );
}
