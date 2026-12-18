// Small legal labels used on every page (footer, cookie notice, consent
// line). The full documents live in documents.ts and load only on /privacy,
// /terms and /cookies.
export type LegalLanguage = "ru" | "kk";

export const legalUi = {
  ru: { back: "На главную", cookiesLink: "Cookie", notice: "Мы используем только необходимые cookie: для входа и безопасности. Рекламы и слежки нет.", noticeMore: "Подробнее", noticeOk: "Понятно", consent: "Продолжая, вы принимаете", consentTerms: "Условия использования", consentAnd: "и", consentPrivacy: "Политику конфиденциальности" },
  kk: { back: "Басты бетке", cookiesLink: "Cookie", notice: "Біз тек қажетті cookie қолданамыз: кіру мен қауіпсіздік үшін. Жарнама мен бақылау жоқ.", noticeMore: "Толығырақ", noticeOk: "Түсінікті", consent: "Жалғастыра отырып, сіз", consentTerms: "Пайдалану шарттарын", consentAnd: "және", consentPrivacy: "Құпиялылық саясатын қабылдайсыз" },
} satisfies Record<LegalLanguage, Record<string, string>>;

export function legalLanguage(language: string | undefined): LegalLanguage {
  return language?.startsWith("kk") ? "kk" : "ru";
}
