import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, CircleDashed } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import type { JobSummary } from "../../api/models/job";
import { repositories } from "../../api/repositories";
import { useAuth } from "../../app/authContext";
import { jobSkills } from "../../lib/jobDetailEffects";
import { matchSkills } from "../../lib/skills";

/** "Matches 4 of 5 requirements" for a signed-in job seeker, from their profile skills. */
export function SkillMatch({ job }: { job: JobSummary }) {
  const { t } = useTranslation();
  const auth = useAuth();
  const seeker = auth.session?.user.role === "job_seeker";
  const profile = useQuery({ queryKey: ["candidate-profile"], queryFn: () => repositories.candidate.getProfile(), enabled: seeker, staleTime: 5 * 60_000 });
  const skills = jobSkills(job);
  if (skills.length < 2) return null;
  if (!seeker) {
    return <div className="skill-match skill-match--guest"><p>{t("skillMatch.guest", { skills: skills.slice(0, 6).join(", ") })}</p><Link to={`/login?returnTo=/jobs/${job.id}`}>{t("skillMatch.signIn")}</Link></div>;
  }
  if (!profile.data) return null;
  if (!profile.data.skills.length) {
    return <div className="skill-match skill-match--guest"><p>{t("skillMatch.noSkills")}</p><Link to="/resume">{t("skillMatch.addSkills")}</Link></div>;
  }
  const { matched, missing } = matchSkills(skills, profile.data.skills);
  return (
    <div className="skill-match" aria-label={t("skillMatch.title")}>
      <p className="skill-match__score"><strong>{t("skillMatch.score", { matched: matched.length, total: skills.length })}</strong></p>
      <ul>
        {matched.map((skill) => <li key={skill} className="is-matched"><CheckCircle2 size={14} aria-hidden="true" />{skill}</li>)}
        {missing.map((skill) => <li key={skill}><CircleDashed size={14} aria-hidden="true" />{skill}</li>)}
      </ul>
      {missing.length ? <p className="skill-match__hint">{t("skillMatch.missing", { skills: missing.slice(0, 3).join(", ") })}</p> : null}
    </div>
  );
}
