import { Globe2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { sourceKind } from "../../lib/jobSource";

export function TelegramMark() {
  return (
    <svg className="source-tag__mark source-tag__mark--telegram" viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="12" cy="12" r="12" fill="#229ED9" />
      <path fill="#fff" d="M5.4 11.7l11.1-4.3c.5-.2 1 .1.8.9l-1.9 8.9c-.1.6-.5.8-1 .5l-2.9-2.1-1.4 1.3c-.2.2-.3.3-.6.3l.2-2.9 5.3-4.8c.2-.2 0-.3-.3-.1l-6.6 4.1-2.8-.9c-.6-.2-.6-.6.1-.9z" />
    </svg>
  );
}

/** Where a vacancy came from: Telegram channel, hh.kz or the company's own site. */
export function SourceTag({ sourceId, sourceName, href }: { sourceId: string; sourceName: string; href?: string }) {
  const { t } = useTranslation();
  const kind = sourceKind(sourceId);
  if (kind === "jobhub") return null;
  const label = kind === "telegram"
    ? sourceName.replace(/^Telegram\s*·\s*/, "")
    : kind === "hh" ? "hh.kz"
    : kind === "company" ? (href ? new URL(href).hostname.replace(/^www\./, "") : t("jobs.source.company"))
    : sourceName;
  const mark = kind === "telegram" ? <TelegramMark />
    : kind === "hh" ? <span className="source-tag__mark source-tag__mark--hh" aria-hidden="true">hh</span>
    : <Globe2 className="source-tag__mark" size={14} aria-hidden="true" />;
  const title = `${t(`jobs.source.${kind}`)}: ${label}`;
  const content = <>{mark}<span className="source-tag__label">{label}</span></>;
  return href
    ? <a className={`source-tag source-tag--${kind}`} href={href} target="_blank" rel="noopener noreferrer nofollow" title={title} aria-label={title}>{content}</a>
    : <span className={`source-tag source-tag--${kind}`} title={title} aria-label={title}>{content}</span>;
}
