import type { JobSummary } from "../api/models/job";
import { extractSkills } from "./skills";

/** Plain one-paragraph text from a markdown or Telegram-style snippet. */
export function plainSnippet(text: string, limit = 260) {
  const plain = text
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/[*_#>`~|]+/g, " ")
    .replace(/\p{Extended_Pictographic}\uFE0F?/gu, "")
    .replace(/^[\s•·►▪\-–—]+/gm, "")
    .replace(/\s+/g, " ")
    .trim();
  if (plain.length <= limit) return plain;
  const cut = plain.slice(0, limit);
  return `${cut.slice(0, Math.max(cut.lastIndexOf(" "), limit - 20)).replace(/[,.;:–—-]+$/, "")}…`;
}

/** Skills shown as "Стек": the job's own tags first, then skills found in its text. */
export function stackFor(job: JobSummary, limit = 6) {
  const found = extractSkills(`${job.title}\n${job.summary ?? ""}`);
  return [...new Set([...job.tags.filter(Boolean), ...found])].slice(0, limit);
}

/** "сегодня", "вчера", "3 дня назад" in the interface language. */
export function relativeDay(value: string | undefined, language: string, now = Date.now()) {
  if (!value) return "";
  const time = new Date(value).getTime();
  if (Number.isNaN(time)) return "";
  const days = Math.round((startOfDay(time) - startOfDay(now)) / 86_400_000);
  if (days < -30) return new Date(time).toLocaleDateString(language.startsWith("kk") ? "kk-KZ" : "ru-RU", { day: "numeric", month: "long" });
  return new Intl.RelativeTimeFormat(language.startsWith("kk") ? "kk" : "ru", { numeric: "auto" }).format(days, "day");
}

function startOfDay(time: number) {
  const date = new Date(time);
  date.setHours(0, 0, 0, 0);
  return date.getTime();
}
