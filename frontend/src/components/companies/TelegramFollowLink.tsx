import { Send } from "lucide-react";
import { useTranslation } from "react-i18next";
import { env } from "../../lib/env";

/** Opens the JobHub bot, which subscribes the person to this company's new vacancies. */
export function TelegramFollowLink({ companyId, compact = false }: { companyId: string; compact?: boolean }) {
  const { t } = useTranslation();
  return (
    <a className={compact ? "telegram-follow-link" : "ui-button ui-button--secondary ui-button--md"} href={`${env.apiUrl}/telegram/follow/company/${encodeURIComponent(companyId)}`} target="_blank" rel="noopener noreferrer">
      <Send size={compact ? 15 : 18} aria-hidden="true" /><span>{t("companies.telegramFollow")}</span>
    </a>
  );
}
