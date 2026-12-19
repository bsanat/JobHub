import { SlidersHorizontal } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { onCookieSettings, readCookieConsent, saveCookieConsent, type CookieConsent } from "../../lib/cookieConsent";
import { legalLanguage, legalUi } from "../../legal/ui";
import "./legal-notice.css";

// Cookie banner: accept all, keep only the necessary ones, or choose. The
// choice is remembered in this browser; until then the banner shows.
export function CookieNotice() {
  const { i18n } = useTranslation();
  const [open, setOpen] = useState(() => !readCookieConsent());
  const [choosing, setChoosing] = useState(false);
  const [functional, setFunctional] = useState(true);
  // The footer link opens the saved choice, so people can change their mind.
  useEffect(() => onCookieSettings(() => {
    setFunctional(readCookieConsent() !== "essential");
    setChoosing(true);
    setOpen(true);
  }), []);
  if (!open) return null;
  const ui = legalUi[legalLanguage(i18n.language)];

  const decide = (value: CookieConsent) => {
    saveCookieConsent(value);
    setOpen(false);
  };

  return (
    <aside className="cookie-notice" role="dialog" aria-labelledby="cookie-notice-title">
      <h2 id="cookie-notice-title">{ui.noticeTitle}</h2>
      <p>
        {ui.notice} <Link to="/cookies">{ui.noticeMore}</Link>.
      </p>
      {choosing ? (
        <div className="cookie-notice__prefs">
          <div className="cookie-notice__pref">
            <div>
              <strong>{ui.essentialTitle}</strong>
              <span>{ui.essentialText}</span>
            </div>
            <em>{ui.alwaysOn}</em>
          </div>
          <label className="cookie-notice__pref">
            <div>
              <strong>{ui.functionalTitle}</strong>
              <span>{ui.functionalText}</span>
            </div>
            <input type="checkbox" role="switch" checked={functional} onChange={(event) => setFunctional(event.target.checked)} />
          </label>
        </div>
      ) : null}
      <div className="cookie-notice__actions">
        {choosing ? (
          <button type="button" className="cookie-notice__primary" onClick={() => decide(functional ? "all" : "essential")}>{ui.save}</button>
        ) : (
          <>
            <button type="button" className="cookie-notice__primary" onClick={() => decide("all")}>{ui.acceptAll}</button>
            <button type="button" className="cookie-notice__secondary" onClick={() => decide("essential")}>{ui.rejectOptional}</button>
            <button type="button" className="cookie-notice__outline" onClick={() => setChoosing(true)}>
              <SlidersHorizontal size={18} aria-hidden="true" />
              {ui.preferences}
            </button>
          </>
        )}
      </div>
    </aside>
  );
}
