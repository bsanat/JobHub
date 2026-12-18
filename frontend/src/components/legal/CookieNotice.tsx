import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { legalLanguage, legalUi } from "../../legal/documents";
import "./legal-notice.css";

const STORAGE_KEY = "jobhub.cookieNotice";

function wasDismissed() {
  try {
    return window.localStorage.getItem(STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

// A small, non-blocking note: the site sets only necessary cookies, so no
// consent is asked; closing it is remembered in this browser.
export function CookieNotice() {
  const { i18n } = useTranslation();
  const [open, setOpen] = useState(() => !wasDismissed());
  if (!open) return null;
  const ui = legalUi[legalLanguage(i18n.language)];

  const close = () => {
    try {
      window.localStorage.setItem(STORAGE_KEY, "1");
    } catch {
      // Private mode: the note simply shows again next time.
    }
    setOpen(false);
  };

  return (
    <aside className="cookie-notice" role="region" aria-label="Cookie">
      <p>
        {ui.notice} <Link to="/cookies">{ui.noticeMore}</Link>
      </p>
      <button type="button" className="cookie-notice__ok" onClick={close}>
        {ui.noticeOk}
      </button>
    </aside>
  );
}
