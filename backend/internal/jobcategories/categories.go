// Package jobcategories sorts vacancies into the twenty site categories by
// their title, category and company text. Keep keys and patterns in step with
// frontend/src/lib/jobCategories.ts.
package jobcategories

import "regexp"

type Category struct {
	Key, RU, KK string
	pattern     *regexp.Regexp
}

func c(key, ru, kk, pattern string) Category {
	return Category{Key: key, RU: ru, KK: kk, pattern: regexp.MustCompile(`(?i)` + pattern)}
}

var All = []Category{
	c("it", "IT и разработка", "IT және әзірлеу", `(разработ|программист|developer|backend|frontend|devops|\bqa\b|software|information technology|\bit\b)`),
	c("sales", "Продажи", "Сату", `(продаж|sales|менеджер по работе с клиентами)`),
	c("marketing", "Маркетинг и реклама", "Маркетинг және жарнама", `(маркет|marketing|brand|smm|реклам)`),
	c("finance", "Финансы и бухгалтерия", "Қаржы және бухгалтерия", `(финанс|financ|бухгалт|accountant|аудит|audit|банк)`),
	c("engineering", "Инженерия и производство", "Инженерия және өндіріс", `(инженер|engineer|производств|manufactur|технолог)`),
	c("customerService", "Поддержка клиентов", "Клиенттерді қолдау", `(обслужив|support|customer|клиент|call.?center|оператор)`),
	c("hr", "HR и персонал", "HR және персонал", `(human resource|\bhr\b|персонал|рекрут|recruit|талант)`),
	c("aviation", "Авиация", "Авиация", `(air astana|pilot|пилот|cabin crew|бортпровод|aviation|авиа)`),
	c("logistics", "Логистика и склад", "Логистика және қойма", `(логист|logistic|склад|warehouse|водител|driver|курьер|courier|supply chain)`),
	c("medicine", "Медицина и фармацевтика", "Медицина және фармацевтика", `(врач|медиц|medical|doctor|nurse|медсестр|фармац|pharm)`),
	c("education", "Образование", "Білім беру", `(учител|преподав|teacher|tutor|образован|education)`),
	c("design", "Дизайн и креатив", "Дизайн және шығармашылық", `(дизайн|design|ux|ui\b|иллюстр|креатив|creative)`),
	c("construction", "Строительство и недвижимость", "Құрылыс және жылжымайтын мүлік", `(строит|construction|прораб|архитект|architect|недвижим|real estate)`),
	c("retail", "Розница и торговля", "Бөлшек сауда", `(продав|кассир|cashier|retail|розниц|магазин|merchandis)`),
	c("hospitality", "Рестораны и гостиницы", "Мейрамхана және қонақүй", `(повар|cook|chef|официант|waiter|бариста|barista|гостиниц|hotel|ресторан)`),
	c("legal", "Юриспруденция", "Заң", `(юрист|юридич|lawyer|legal|адвокат|compliance)`),
	c("management", "Управление и консалтинг", "Басқару және консалтинг", `(руководител|директор|director|head of|manager|менеджер проект|консалт|consult)`),
	c("analytics", "Аналитика и данные", "Аналитика және деректер", `(аналит|analyst|analytics|data|данн)`),
	c("energy", "Нефть, газ и энергетика", "Мұнай, газ және энергетика", `(нефт|газ|oil|gas|энерг|energy|горн|mining)`),
	c("telecom", "Телеком и связь", "Телеком және байланыс", `(телеком|telecom|сетев|network|связ|kcell|beeline|tele2)`),
}

// ByKey returns the category with this key.
func ByKey(key string) (Category, bool) {
	for _, item := range All {
		if item.Key == key {
			return item, true
		}
	}
	return Category{}, false
}

// Name is the category name in "ru" or "kk".
func (c Category) Name(language string) string {
	if language == "kk" {
		return c.KK
	}
	return c.RU
}

// Matches reports whether a vacancy's text falls into this category.
func (c Category) Matches(text string) bool { return c.pattern.MatchString(text) }

// MatchesAny reports whether text falls into any of the keys; no keys means every vacancy.
func MatchesAny(keys []string, text string) bool {
	if len(keys) == 0 {
		return true
	}
	for _, key := range keys {
		if item, ok := ByKey(key); ok && item.Matches(text) {
			return true
		}
	}
	return false
}
