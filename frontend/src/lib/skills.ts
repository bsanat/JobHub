// A small dictionary of skills common in Kazakhstan vacancies. Matching is
// plain text search, shown as "N of M": no invented "AI match" percentages.
const SKILLS: [string, RegExp][] = [
  ["Python", /\bpython\b/i], ["Java", /\bjava\b(?!script)/i], ["JavaScript", /\bjavascript\b|\bjs\b/i], ["TypeScript", /\btypescript\b/i],
  ["Go", /\bgolang\b|\bgo\s+developer|\bна\s+go\b/i], ["PHP", /\bphp\b/i], ["C#", /\bc#|\.net\b/i], ["C++", /\bc\+\+/i], ["Kotlin", /\bkotlin\b/i], ["Swift", /\bswift\b/i],
  ["React", /\breact\b/i], ["Vue", /\bvue(\.js)?\b/i], ["Angular", /\bangular\b/i], ["Node.js", /\bnode(\.js)?\b/i], ["Spring", /\bspring\b/i], ["Django", /\bdjango\b/i],
  ["SQL", /\bsql\b|\bsql-запрос/i], ["PostgreSQL", /\bpostgres(ql)?\b/i], ["MySQL", /\bmysql\b/i], ["Oracle", /\boracle\b/i], ["MongoDB", /\bmongo(db)?\b/i], ["Redis", /\bredis\b/i],
  ["Kafka", /\bkafka\b/i], ["Docker", /\bdocker\b/i], ["Kubernetes", /\bkubernetes\b|\bk8s\b/i], ["Linux", /\blinux\b/i], ["Git", /\bgit\b/i], ["CI/CD", /\bci\/cd\b/i],
  ["AWS", /\baws\b/i], ["Excel", /\bexcel\b|эксел/i], ["Power BI", /\bpower\s?bi\b/i], ["Tableau", /\btableau\b/i], ["1С", /(^|[^\p{L}\d])1[сc](?![\p{L}\d])/iu],
  ["Figma", /\bfigma\b/i], ["Photoshop", /\bphotoshop\b/i], ["SMM", /\bsmm\b/i], ["SEO", /\bseo\b/i], ["Jira", /\bjira\b/i],
  ["Machine Learning", /machine learning|\bml\b|машинн\S* обучен/i], ["Английский язык", /английск|\benglish\b/i], ["Казахский язык", /казахск|қазақ тілі/i],
  ["Водительские права", /водительск\S* (прав|удостовер)|права категории/i], ["Продажи", /продаж/i], ["Переговоры", /переговор/i], ["Бухучёт", /бухгалтерск|бухучет|бухучёт/i],
];

export function extractSkills(text: string): string[] {
  return SKILLS.filter(([, pattern]) => pattern.test(text)).map(([name]) => name);
}

const norm = (s: string) => s.trim().toLocaleLowerCase().replace(/\s+/g, " ");

/** Splits a job's skills into those the candidate lists and those missing. */
export function matchSkills(jobSkills: string[], candidateSkills: string[]) {
  const mine = candidateSkills.map(norm);
  const has = (skill: string) => {
    const s = norm(skill);
    return mine.some((m) => m === s || (m.length > 2 && (m.includes(s) || s.includes(m))));
  };
  return { matched: jobSkills.filter(has), missing: jobSkills.filter((skill) => !has(skill)) };
}

const STOP = new Set(["и", "в", "на", "по", "для", "с", "the", "of", "and", "senior", "middle", "junior", "lead", "старший", "младший", "ведущий", "главный"]);

/** The most telling word of a title: "Менеджер по продажам" → "Менеджер". */
export function titleKeyword(title: string) {
  return title.split(/[^\p{L}\d+#]+/u).find((word) => word.length > 2 && !STOP.has(word.toLocaleLowerCase())) ?? "";
}
