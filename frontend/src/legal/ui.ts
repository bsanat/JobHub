// Small legal labels used on every page (footer, cookie notice, consent
// line). The full documents live in documents.ts and load only on /privacy,
// /terms and /cookies.
export type LegalLanguage = "ru" | "kk";

export const legalUi = {
  ru: { back: "На главную", cookiesLink: "Cookie", noticeTitle: "Уведомление Cookie", notice: "Мы используем необходимые cookie, чтобы вы могли войти и сайт был защищён. С вашего разрешения сайт также запоминает в браузере город поиска и недавно просмотренные вакансии. Рекламных cookie нет, посещения считаем обезличенно и без cookie. Примите все, отклоните второстепенные или выберите сами. Подробнее в", noticeMore: "Уведомлении Cookie", acceptAll: "Принять все cookie", rejectOptional: "Отклонить второстепенные cookie", preferences: "Настройки cookie", save: "Сохранить выбор", essentialTitle: "Необходимые", essentialText: "Вход, защита от ботов и выбранный язык. Без них сайт не работает.", alwaysOn: "Всегда включены", functionalTitle: "Функциональные", functionalText: "Город в поиске и список «Вы недавно смотрели». Хранятся только в вашем браузере.", consent: "Продолжая, вы принимаете", consentTerms: "Условия использования", consentAnd: "и", consentPrivacy: "Политику конфиденциальности" },
  kk: { back: "Басты бетке", cookiesLink: "Cookie", noticeTitle: "Cookie туралы хабарлама", notice: "Аккаунтқа кіру және сайт қауіпсіздігі үшін қажетті cookie қолданамыз. Рұқсатыңызбен сайт браузерде іздеу қаласын және жақында қараған вакансияларды да есте сақтайды. Жарнамалық cookie жоқ, кіру санын cookie-сіз, иесіздендірілген түрде есептейміз. Барлығын қабылдаңыз, қосымшаларын қабылдамаңыз немесе өзіңіз таңдаңыз. Толығырақ:", noticeMore: "Cookie туралы хабарлама", acceptAll: "Барлық cookie қабылдау", rejectOptional: "Қосымша cookie қабылдамау", preferences: "Cookie баптаулары", save: "Таңдауды сақтау", essentialTitle: "Қажетті", essentialText: "Кіру, боттардан қорғау және таңдалған тіл. Оларсыз сайт жұмыс істемейді.", alwaysOn: "Әрқашан қосулы", functionalTitle: "Функционалдық", functionalText: "Іздеудегі қала және «Жақында қарағандарыңыз» тізімі. Тек браузеріңізде сақталады.", consent: "Жалғастыра отырып, сіз", consentTerms: "Пайдалану шарттарын", consentAnd: "және", consentPrivacy: "Құпиялылық саясатын қабылдайсыз" },
} satisfies Record<LegalLanguage, Record<string, string>>;

export function legalLanguage(language: string | undefined): LegalLanguage {
  return language?.startsWith("kk") ? "kk" : "ru";
}
