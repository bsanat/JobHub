package tgbot

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"jobhub-ai/backend/internal/jobcategories"
	"jobhub-ai/backend/internal/locations"
	"jobhub-ai/backend/internal/providers/telegram"
)

// Messenger is the part of the Telegram client the bot uses.
type Messenger interface {
	SendKeyboard(ctx context.Context, chatID int64, text string, rows [][]telegram.Button) (int64, error)
	EditKeyboard(ctx context.Context, chatID, messageID int64, text string, rows [][]telegram.Button) error
	AnswerButton(ctx context.Context, id, text string) error
}

// SiteAlerts handles saved searches made on the site (/start <code>).
type SiteAlerts interface {
	HandleMessage(ctx context.Context, msg telegram.DirectMessage)
	UnsubscribeChat(ctx context.Context, chatID int64) (int64, error)
}

type Bot struct {
	Store      Store
	Telegram   Messenger
	Alerts     SiteAlerts // may be nil
	BaseURL    string     // public site, e.g. https://jobhub.kz
	ChannelURL string     // https://t.me/<channel>; empty hides the button
	GroupURL   string     // https://t.me/<group>; empty hides the button
	Logger     *slog.Logger
	Now        func() time.Time
}

func (b *Bot) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// Handle answers one update: a private message or a button press.
func (b *Bot) Handle(ctx context.Context, update telegram.Update) {
	if press, ok := update.ButtonPress(); ok {
		b.press(ctx, press)
		return
	}
	if msg, ok := update.DirectMessage(); ok {
		b.message(ctx, msg)
	}
}

func language(code string) string {
	if strings.HasPrefix(code, "kk") || strings.HasPrefix(code, "kz") {
		return "kk"
	}
	return "ru"
}

func pick(lang, ru, kk string) string {
	if lang == "kk" {
		return kk
	}
	return ru
}

func (b *Bot) send(ctx context.Context, chatID int64, text string, rows [][]telegram.Button) {
	if _, err := b.Telegram.SendKeyboard(ctx, chatID, text, rows); err != nil {
		b.Logger.Warn("telegram bot reply failed", "error", err)
	}
}

func (b *Bot) message(ctx context.Context, msg telegram.DirectMessage) {
	fields := strings.Fields(msg.Text)
	if len(fields) == 0 {
		return
	}
	command := strings.SplitN(fields[0], "@", 2)[0]
	if command == "/start" && len(fields) > 1 && strings.HasPrefix(fields[1], "co_") {
		b.followFromSite(ctx, msg, strings.TrimPrefix(fields[1], "co_"))
		return
	}
	if command == "/start" && len(fields) > 1 && b.Alerts != nil {
		b.Alerts.HandleMessage(ctx, msg) // a saved search from the site
		return
	}
	lang := language(msg.LanguageCode)
	switch command {
	case "/start":
		s, err := b.Store.Register(ctx, Subscriber{ChatID: msg.ChatID, UserID: msg.UserID, Username: msg.Username, FirstName: msg.FirstName, Language: lang})
		if err != nil {
			b.Logger.Error("telegram bot registration failed", "error", err)
			return
		}
		b.send(ctx, msg.ChatID, b.welcomeText(s), b.welcomeButtons(lang))
	case "/categories":
		s, ok := b.subscriber(ctx, msg.ChatID, lang)
		if ok {
			b.send(ctx, msg.ChatID, categoriesText(s.Language), categoryButtons(s))
		}
	case "/companies":
		s, ok := b.subscriber(ctx, msg.ChatID, lang)
		if ok {
			b.sendCompanies(ctx, s, 0)
		}
	case "/city":
		s, ok := b.subscriber(ctx, msg.ChatID, lang)
		if ok {
			b.send(ctx, msg.ChatID, cityText(s.Language), cityButtons(s.Language))
		}
	case "/stop":
		stopped, err := b.Store.Stop(ctx, msg.ChatID)
		if err != nil {
			b.Logger.Error("telegram bot stop failed", "error", err)
			return
		}
		var searches int64
		if b.Alerts != nil {
			if searches, err = b.Alerts.UnsubscribeChat(ctx, msg.ChatID); err != nil {
				b.Logger.Error("job alert unsubscribe failed", "error", err)
			}
		}
		if !stopped && searches == 0 {
			b.send(ctx, msg.ChatID, pick(lang, "У вас нет активных подписок. Подписаться: /start", "Сізде белсенді жазылым жоқ. Жазылу: /start"), nil)
			return
		}
		b.send(ctx, msg.ChatID, pick(lang, "Уведомления отключены. Включить снова: /start", "Хабарландырулар өшірілді. Қайта қосу: /start"), nil)
	default:
		b.send(ctx, msg.ChatID, helpText(lang), nil)
	}
}

// subscriber loads a registered person, or asks them to /start first.
func (b *Bot) subscriber(ctx context.Context, chatID int64, lang string) (Subscriber, bool) {
	s, err := b.Store.Get(ctx, chatID)
	if errors.Is(err, ErrNotFound) || (err == nil && s.Status != "active") {
		b.send(ctx, chatID, pick(lang, "Сначала нажмите /start.", "Алдымен /start басыңыз."), nil)
		return Subscriber{}, false
	}
	if err != nil {
		b.Logger.Error("telegram bot lookup failed", "error", err)
		return Subscriber{}, false
	}
	return s, true
}

func (b *Bot) welcomeText(s Subscriber) string {
	name := html.EscapeString(strings.TrimSpace(s.FirstName))
	if name == "" {
		name = pick(s.Language, "друг", "дос")
	}
	return pick(s.Language,
		fmt.Sprintf("Здравствуйте, %s! Вы зарегистрированы в <b>JobHub</b>.\n\n1. Подпишитесь на наш канал и вступите в группу: там свежие вакансии и обсуждения.\n2. Выберите категории и город, и я пришлю новую вакансию, как только она появится.", name),
		fmt.Sprintf("Сәлеметсіз бе, %s! Сіз <b>JobHub</b>-қа тіркелдіңіз.\n\n1. Арнамызға жазылып, топқа қосылыңыз: онда жаңа вакансиялар мен талқылаулар бар.\n2. Санаттар мен қаланы таңдаңыз, жаңа вакансия шыққан бойда жіберемін.", name))
}

func (b *Bot) welcomeButtons(lang string) [][]telegram.Button {
	var rows [][]telegram.Button
	var links []telegram.Button
	if b.ChannelURL != "" {
		links = append(links, telegram.Button{Text: pick(lang, "📢 Канал JobHub", "📢 JobHub арнасы"), URL: b.ChannelURL})
	}
	if b.GroupURL != "" {
		links = append(links, telegram.Button{Text: pick(lang, "💬 Группа", "💬 Топ"), URL: b.GroupURL})
	}
	if len(links) > 0 {
		rows = append(rows, links)
	}
	return append(rows,
		[]telegram.Button{{Text: pick(lang, "Выбрать категории →", "Санаттарды таңдау →"), Data: "cats"}},
		[]telegram.Button{{Text: pick(lang, "Выбрать компании →", "Компанияларды таңдау →"), Data: "comps"}})
}

// followFromSite handles the site's "Subscribe" button: /start co_<company id>.
func (b *Bot) followFromSite(ctx context.Context, msg telegram.DirectMessage, companyID string) {
	lang := language(msg.LanguageCode)
	s, err := b.Store.Register(ctx, Subscriber{ChatID: msg.ChatID, UserID: msg.UserID, Username: msg.Username, FirstName: msg.FirstName, Language: lang})
	if err == nil {
		s, err = b.Store.FollowCompany(ctx, msg.ChatID, companyID)
	}
	if errors.Is(err, ErrNotFound) {
		b.send(ctx, msg.ChatID, pick(lang, "Компания не найдена. Выберите из списка: /companies", "Компания табылмады. Тізімнен таңдаңыз: /companies"), nil)
		return
	}
	if err != nil {
		b.Logger.Error("telegram company follow failed", "error", err)
		return
	}
	b.send(ctx, msg.ChatID, b.doneText(ctx, s), b.welcomeButtons(s.Language))
}

const companiesPerPage = 20

func companiesText(lang string) string {
	return pick(lang,
		"Выберите компании: их новые вакансии будут приходить всегда, в любом городе.",
		"Компанияларды таңдаңыз: олардың жаңа вакансиялары кез келген қалада әрқашан келеді.")
}

func (b *Bot) companyButtons(ctx context.Context, s Subscriber) ([][]telegram.Button, error) {
	list, err := b.Store.TopCompanies(ctx, companiesPerPage)
	if err != nil {
		return nil, err
	}
	followed := map[string]bool{}
	for _, id := range s.Companies {
		followed[id] = true
	}
	shown := map[string]bool{}
	for _, c := range list {
		shown[c.ID] = true
	}
	var missing []string
	for _, id := range s.Companies {
		if !shown[id] {
			missing = append(missing, id)
		}
	}
	extra, err := b.Store.CompanyNames(ctx, missing) // followed companies outside the top list
	if err != nil {
		return nil, err
	}
	var rows [][]telegram.Button
	for i, c := range append(extra, list...) {
		label := c.Name
		if followed[c.ID] {
			label = "✅ " + label
		}
		button := telegram.Button{Text: label, Data: "co:" + c.ID}
		if i%2 == 0 {
			rows = append(rows, []telegram.Button{button})
		} else {
			rows[len(rows)-1] = append(rows[len(rows)-1], button)
		}
	}
	return append(rows, []telegram.Button{{Text: pick(s.Language, "Готово →", "Дайын →"), Data: "co:done"}}), nil
}

// sendCompanies shows the company picker, as a new message or in place of messageID.
func (b *Bot) sendCompanies(ctx context.Context, s Subscriber, messageID int64) {
	rows, err := b.companyButtons(ctx, s)
	if err != nil {
		b.Logger.Error("telegram company list failed", "error", err)
		return
	}
	if messageID == 0 {
		b.send(ctx, s.ChatID, companiesText(s.Language), rows)
	} else if err := b.Telegram.EditKeyboard(ctx, s.ChatID, messageID, companiesText(s.Language), rows); err != nil {
		b.Logger.Warn("telegram bot edit failed", "error", err)
	}
}

func categoriesText(lang string) string {
	return pick(lang,
		"Выберите одну или несколько категорий. Нажмите ещё раз, чтобы убрать.",
		"Бір немесе бірнеше санатты таңдаңыз. Алып тастау үшін қайта басыңыз.")
}

func categoryButtons(s Subscriber) [][]telegram.Button {
	chosen := map[string]bool{}
	for _, key := range s.Categories {
		chosen[key] = true
	}
	var rows [][]telegram.Button
	for i, c := range jobcategories.All {
		label := c.Name(s.Language)
		if chosen[c.Key] {
			label = "✅ " + label
		}
		button := telegram.Button{Text: label, Data: "c:" + c.Key}
		if i%2 == 0 {
			rows = append(rows, []telegram.Button{button})
		} else {
			rows[len(rows)-1] = append(rows[len(rows)-1], button)
		}
	}
	return append(rows, []telegram.Button{
		{Text: pick(s.Language, "Все категории", "Барлық санат"), Data: "c:all"},
		{Text: pick(s.Language, "Готово →", "Дайын →"), Data: "c:done"},
	})
}

func cityText(lang string) string {
	return pick(lang, "В каком городе ищете работу?", "Қай қаладан жұмыс іздейсіз?")
}

func cityButtons(lang string) [][]telegram.Button {
	rows := [][]telegram.Button{{{Text: pick(lang, "Любой город", "Кез келген қала"), Data: "city:any"}}}
	for i, city := range locations.Cities {
		button := telegram.Button{Text: locations.Name(city.ID, lang), Data: "city:" + city.ID}
		if i%3 == 0 {
			rows = append(rows, []telegram.Button{button})
		} else {
			rows[len(rows)-1] = append(rows[len(rows)-1], button)
		}
	}
	return rows
}

func helpText(lang string) string {
	return pick(lang,
		"Я присылаю новые вакансии JobHub.\n/start: регистрация\n/categories: выбрать категории\n/companies: выбрать компании\n/city: выбрать город\n/stop: отключить уведомления",
		"Мен JobHub-тағы жаңа вакансияларды жіберемін.\n/start: тіркелу\n/categories: санаттарды таңдау\n/companies: компанияларды таңдау\n/city: қаланы таңдау\n/stop: хабарландыруларды өшіру")
}

// Summary describes a subscription: "IT и разработка, Продажи · Алматы; компании: Kaspi.kz".
func Summary(s Subscriber, companies []string) string {
	var names []string
	for _, key := range s.Categories {
		if c, ok := jobcategories.ByKey(key); ok {
			names = append(names, c.Name(s.Language))
		}
	}
	what := strings.Join(names, ", ")
	if what == "" && (allCategories(s) || len(s.Companies) == 0) {
		what = pick(s.Language, "все категории", "барлық санат")
	}
	var parts []string
	if what != "" {
		where := pick(s.Language, "любой город", "кез келген қала")
		if s.CityID != "" {
			where = locations.Name(s.CityID, s.Language)
		}
		parts = append(parts, what+" · "+where)
	}
	if len(companies) > 0 {
		parts = append(parts, pick(s.Language, "компании: ", "компаниялар: ")+strings.Join(companies, ", "))
	}
	return strings.Join(parts, "; ")
}

func allCategories(s Subscriber) bool { return slices.Contains(s.Categories, "all") }

func (b *Bot) press(ctx context.Context, p telegram.ButtonPress) {
	answered := false
	answer := func(text string) {
		answered = true
		if err := b.Telegram.AnswerButton(ctx, p.ID, text); err != nil {
			b.Logger.Warn("telegram bot answer failed", "error", err)
		}
	}
	defer func() {
		if !answered {
			answer("")
		}
	}()
	lang := language(p.LanguageCode)
	s, err := b.Store.Get(ctx, p.ChatID)
	if errors.Is(err, ErrNotFound) || (err == nil && s.Status != "active") {
		answer(pick(lang, "Сначала нажмите /start", "Алдымен /start басыңыз"))
		return
	}
	if err != nil {
		b.Logger.Error("telegram bot lookup failed", "error", err)
		return
	}
	edit := func(text string, rows [][]telegram.Button) {
		if err := b.Telegram.EditKeyboard(ctx, p.ChatID, p.MessageID, text, rows); err != nil {
			b.Logger.Warn("telegram bot edit failed", "error", err)
		}
	}
	switch data := p.Data; {
	case data == "comps":
		b.sendCompanies(ctx, s, 0)
	case data == "co:done":
		edit(b.doneText(ctx, s), [][]telegram.Button{{{Text: pick(s.Language, "Открыть вакансии", "Вакансияларды ашу"), URL: b.BaseURL + "/jobs"}}})
	case strings.HasPrefix(data, "co:"):
		if s, err = b.Store.ToggleCompany(ctx, p.ChatID, strings.TrimPrefix(data, "co:")); err == nil {
			b.sendCompanies(ctx, s, p.MessageID)
		} else if errors.Is(err, ErrNotFound) {
			err = nil // unknown or malformed company id
		}
	case data == "cats":
		b.send(ctx, p.ChatID, categoriesText(s.Language), categoryButtons(s))
	case data == "c:all":
		if s, err = b.Store.ClearCategories(ctx, p.ChatID); err == nil {
			edit(categoriesText(s.Language), categoryButtons(s))
			answer(pick(s.Language, "Буду присылать все категории", "Барлық санатты жіберемін"))
		}
	case data == "c:done":
		edit(cityText(s.Language), cityButtons(s.Language))
	case strings.HasPrefix(data, "c:"):
		key := strings.TrimPrefix(data, "c:")
		if _, ok := jobcategories.ByKey(key); !ok {
			return
		}
		if s, err = b.Store.ToggleCategory(ctx, p.ChatID, key); err == nil {
			edit(categoriesText(s.Language), categoryButtons(s))
		}
	case strings.HasPrefix(data, "city:"):
		city := strings.TrimPrefix(data, "city:")
		if city == "any" {
			city = ""
		} else if !locations.Valid(city) {
			return
		}
		if s, err = b.Store.SetCity(ctx, p.ChatID, city); err == nil {
			edit(b.doneText(ctx, s), [][]telegram.Button{{{Text: pick(s.Language, "Открыть вакансии", "Вакансияларды ашу"), URL: b.BaseURL + "/jobs"}}})
			b.sendLatest(ctx, s)
		}
	}
	if err != nil {
		b.Logger.Error("telegram bot update failed", "error", err)
	}
}

func (b *Bot) doneText(ctx context.Context, s Subscriber) string {
	var names []string
	companies, err := b.Store.CompanyNames(ctx, s.Companies)
	if err != nil {
		b.Logger.Warn("telegram company names failed", "error", err)
	}
	for _, c := range companies {
		names = append(names, c.Name)
	}
	summary := Summary(s, names)
	return pick(s.Language,
		"Готово! Ваша подписка: <b>"+html.EscapeString(summary)+"</b>.\nНовые вакансии пришлю, как только они появятся на JobHub.\n\nИзменить: /categories, /companies, /city. Отключить: /stop",
		"Дайын! Жазылымыңыз: <b>"+html.EscapeString(summary)+"</b>.\nЖаңа вакансиялар JobHub-қа түскен бойда жіберемін.\n\nӨзгерту: /categories, /companies, /city. Өшіру: /stop")
}

// sendLatest shows a few matching vacancies from the last week right after setup.
func (b *Bot) sendLatest(ctx context.Context, s Subscriber) {
	now := b.now()
	jobs, err := b.Store.NewJobs(ctx, now.Add(-7*24*time.Hour), now, 300)
	if err != nil {
		b.Logger.Error("telegram bot latest jobs failed", "error", err)
		return
	}
	matched := Match(s, jobs)
	if len(matched) == 0 {
		return
	}
	title := pick(s.Language, "Вакансии за последнюю неделю", "Соңғы аптадағы вакансиялар")
	b.send(ctx, s.ChatID, Digest(s, title, matched, b.BaseURL), nil)
}

// Match keeps vacancies of followed companies (any city) and vacancies in
// the chosen categories and city. Following only companies means only them.
func Match(s Subscriber, jobs []Job) []Job {
	byCategory := len(s.Categories) > 0 || len(s.Companies) == 0
	var out []Job
	for _, j := range jobs {
		if j.CompanyID != "" && slices.Contains(s.Companies, j.CompanyID) {
			out = append(out, j)
			continue
		}
		if !byCategory || (s.CityID != "" && j.CityID != s.CityID) {
			continue
		}
		if allCategories(s) || jobcategories.MatchesAny(s.Categories, j.Text()) {
			out = append(out, j)
		}
	}
	return out
}

const digestLimit = 8

// Digest is an HTML message listing up to eight vacancies.
func Digest(s Subscriber, title string, jobs []Job, base string) string {
	var sb strings.Builder
	sb.WriteString("<b>" + html.EscapeString(title) + ": " + fmt.Sprint(len(jobs)) + "</b>\n")
	for i, j := range jobs {
		if i == digestLimit {
			more := len(jobs) - digestLimit
			sb.WriteString("\n" + pick(s.Language, fmt.Sprintf("И ещё %d на сайте: ", more), fmt.Sprintf("Сайтта тағы %d: ", more)) + html.EscapeString(base+"/jobs"))
			break
		}
		link := base + "/jobs/" + url.PathEscape(j.ID) + "?utm_source=telegram&utm_medium=bot"
		sb.WriteString("\n• <a href=\"" + html.EscapeString(link) + "\">" + html.EscapeString(j.Title) + "</a>")
		var details []string
		if j.Company != "" {
			details = append(details, j.Company)
		}
		if j.CityID != "" {
			details = append(details, locations.Name(j.CityID, s.Language))
		}
		if j.Salary != "" {
			details = append(details, j.Salary)
		}
		if len(details) > 0 {
			sb.WriteString("\n   " + html.EscapeString(strings.Join(details, " · ")))
		}
	}
	return sb.String()
}

// LinkFromEnv reads a t.me link; anything else is ignored.
func LinkFromEnv(name string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if u, err := url.Parse(value); err == nil && u.Scheme == "https" && (u.Host == "t.me" || u.Host == "telegram.me") && len(u.Path) > 1 {
		return value
	}
	return ""
}
