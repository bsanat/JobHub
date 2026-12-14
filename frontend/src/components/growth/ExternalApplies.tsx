import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { BellRing, ExternalLink } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { growthRepository } from "../../api/http/HttpGrowthRepository";
import { titleKeyword } from "../../lib/skills";

const WEEK = 7 * 24 * 3600 * 1000;

/** Vacancies the candidate opened "apply on the company site" for, with a nudge after a week of silence. */
export function ExternalApplies() {
  const { t, i18n } = useTranslation();
  const applies = useQuery({ queryKey: ["external-applies"], queryFn: growthRepository.listExternalApplies });
  const [now] = useState(() => Date.now());
  if (!applies.data?.length) return null;
  const stale = applies.data.filter((item) => now - new Date(item.createdAt).getTime() > WEEK);
  const date = (value: string) => new Date(value).toLocaleDateString(i18n.language === "ru" ? "ru-RU" : "kk-KZ", { day: "numeric", month: "long" });
  return (
    <section className="external-applies" aria-labelledby="external-applies-title">
      <h2 id="external-applies-title">{t("externalApplies.title")}</h2>
      <p>{t("externalApplies.lead")}</p>
      {stale.length ? (
        <div className="external-applies__reminder" role="note">
          <BellRing size={18} aria-hidden="true" />
          <p>{t("externalApplies.reminder", { count: stale.length })} <Link to={`/jobs?q=${encodeURIComponent(titleKeyword(stale[0].title))}`}>{t("externalApplies.similar")}</Link></p>
        </div>
      ) : null}
      <ul>
        {applies.data.map((item) => (
          <li key={item.jobId}>
            <div>
              <Link to={`/jobs/${item.jobId}`}><strong>{item.title}</strong></Link>
              <small>{[item.company, item.source, t("externalApplies.clicked", { date: date(item.createdAt) })].filter(Boolean).join(" · ")}</small>
            </div>
            {item.open && item.url ? <a className="text-link" href={item.url} target="_blank" rel="noopener noreferrer">{t("externalApplies.open")}<ExternalLink size={14} aria-hidden="true" /></a> : <span className="external-applies__closed">{t("externalApplies.closed")}</span>}
          </li>
        ))}
      </ul>
    </section>
  );
}
