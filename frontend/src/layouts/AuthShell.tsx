import { useEffect, type PropsWithChildren } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { LanguageSelect } from "../components/i18n/LanguageSelect";
import { CookieNotice } from "../components/legal/CookieNotice";
import { openCookieSettings } from "../lib/cookieConsent";
import { legalLanguage, legalUi } from "../legal/ui";

// Minimal frame for sign-in and sign-up: logo, one card, a thin footer.
export function AuthShell({ children }: PropsWithChildren) {
  const { t, i18n } = useTranslation();
  useEffect(() => {
    document.documentElement.lang = i18n.language === "ru" ? "ru" : "kk";
  }, [i18n.language]);
  const language = legalLanguage(i18n.language);
  const ui = legalUi[language];
  return (
    <div className="auth-shell">
      <a className="skip-link" href="#main-content">{t("common.skipToContent")}</a>
      <header className="auth-shell__top">
        <Link className="brand" to="/" aria-label={t("nav.homeLabel")}>
          <img className="brand__logo" src="/brand/jobhub-logo.webp" width="300" height="94" alt="" />
        </Link>
      </header>
      <main id="main-content" className="auth-shell__main">
        {children}
        <p className="auth-shell__consent">
          {ui.consent} <Link to="/terms">{ui.consentTerms}</Link> {ui.consentAnd} <Link to="/privacy">{ui.consentPrivacy}</Link>.
        </p>
      </main>
      <footer className="auth-shell__footer">
        <span>{t("footer.copyright", { year: new Date().getFullYear() })}</span>
        <Link to="/privacy">{t("footer.privacy")}</Link>
        <Link to="/terms">{t("footer.terms")}</Link>
        <Link to="/cookies">{ui.cookiesLink}</Link>
        <button type="button" onClick={openCookieSettings}>{ui.preferences}</button>
        <LanguageSelect />
      </footer>
      <CookieNotice />
    </div>
  );
}
