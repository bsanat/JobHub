import { useState, type FormEvent } from "react";
import { BellRing, Mail } from "lucide-react";
import { useTranslation } from "react-i18next";
import { isAxiosError } from "axios";
import { growthRepository } from "../../api/http/HttpGrowthRepository";
import { Button } from "../ui/Button";
import { Input } from "../ui/FormControls";
import { TelegramMark } from "../jobs/SourceTag";
import { cityName } from "../../lib/cities";

/** "Send me new vacancies like these": Telegram bot or a daily email, no account needed. */
export function AlertSubscribe({ query, city }: { query?: string; city?: string }) {
  const { t, i18n } = useTranslation();
  const language = (i18n.resolvedLanguage ?? i18n.language).startsWith("kk") ? "kk" : "ru";
  const [mode, setMode] = useState<"idle" | "email" | "sent" | "telegram">("idle");
  const [email, setEmail] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const label = [query, city ? cityName(city, language) : ""].filter(Boolean).join(" · ") || t("alerts.everything");

  const fail = (err: unknown) => {
    const code = isAxiosError(err) ? (err.response?.data as { error?: { code?: string } } | undefined)?.error?.code : undefined;
    setError(t(code === "RATE_LIMITED" ? "alerts.rateLimited" : code?.startsWith("ALERTS_") ? "alerts.unavailable" : code === "VALIDATION_ERROR" ? "alerts.invalid" : "alerts.error"));
  };

  const subscribeTelegram = async () => {
    setError("");
    setBusy(true);
    // Open the tab in the click handler so popup blockers allow it, then point it at the bot.
    const tab = window.open("about:blank", "_blank");
    try {
      const result = await growthRepository.createAlert({ channel: "telegram", query: query ?? "", city: city ?? "", language });
      if (result.botUrl) {
        if (tab) tab.location.href = result.botUrl;
        else window.location.href = result.botUrl;
      }
      setMode("telegram");
    } catch (err) {
      tab?.close();
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const subscribeEmail = async (event: FormEvent) => {
    event.preventDefault();
    setError("");
    setBusy(true);
    try {
      await growthRepository.createAlert({ channel: "email", query: query ?? "", city: city ?? "", language, email: email.trim() });
      setMode("sent");
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="alert-subscribe" aria-labelledby="alert-subscribe-title">
      <div className="alert-subscribe__icon" aria-hidden="true"><BellRing size={20} /></div>
      <div className="alert-subscribe__body">
        <h2 id="alert-subscribe-title">{t("alerts.title")}</h2>
        <p>{t("alerts.lead", { label })}</p>
        {mode === "telegram" ? <p className="alert-subscribe__done" role="status">{t("alerts.telegramOpened")}</p> : null}
        {mode === "sent" ? <p className="alert-subscribe__done" role="status">{t("alerts.emailSent", { email })}</p> : null}
        {mode === "email" ? (
          <form className="alert-subscribe__email" onSubmit={subscribeEmail}>
            <Input label={t("alerts.emailLabel")} type="email" required autoComplete="email" value={email} onChange={(event) => setEmail(event.target.value)} />
            <Button type="submit" isLoading={busy}>{t("alerts.emailSubmit")}</Button>
          </form>
        ) : null}
        {mode === "idle" || mode === "telegram" ? (
          <div className="alert-subscribe__actions">
            <Button type="button" className="alert-subscribe__telegram" leadingIcon={<TelegramMark />} isLoading={busy} onClick={() => void subscribeTelegram()}>{t("alerts.telegram")}</Button>
            <Button type="button" variant="secondary" leadingIcon={<Mail size={16} />} onClick={() => setMode("email")}>{t("alerts.email")}</Button>
          </div>
        ) : null}
        {error ? <p className="alert-subscribe__error" role="alert">{error}</p> : null}
      </div>
    </section>
  );
}
