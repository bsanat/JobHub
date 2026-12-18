// Intl has no Kazakh month names in some browsers and prints "2026 M10 9";
// dates are written by hand in Kazakh and by Intl in Russian.
const kkMonths = ["қаңтар", "ақпан", "наурыз", "сәуір", "мамыр", "маусым", "шілде", "тамыз", "қыркүйек", "қазан", "қараша", "желтоқсан"];

export function formatDate(value: string | number | Date | undefined | null, language: string, options: { time?: boolean; utc?: boolean } = {}) {
  if (value === undefined || value === null || value === "" || value === 0) return "—";
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const timeZone = options.utc ? "UTC" : "Asia/Almaty";
  if (!language.startsWith("kk")) {
    return new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "long", year: "numeric", timeZone, ...(options.time ? { hour: "2-digit", minute: "2-digit" } : {}) }).format(date);
  }
  const parts = Object.fromEntries(new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "numeric", year: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone }).formatToParts(date).map((p) => [p.type, p.value]));
  const text = `${parts.year} ж. ${Number(parts.day)} ${kkMonths[Number(parts.month) - 1]}`;
  return options.time ? `${text}, ${parts.hour}:${parts.minute}` : text;
}
