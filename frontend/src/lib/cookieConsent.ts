// Cookie choice from the banner. "essential" keeps only what the site needs
// (sign-in, security, language); "all" also lets it remember the search city
// and recently viewed jobs in this browser.
export type CookieConsent = "all" | "essential";

const KEY = "jobhub.cookieConsent";
const FUNCTIONAL_KEYS = ["jobhub.searchCity", "jobhub.recentJobs"];

const OPEN_EVENT = "jobhub:cookie-settings";

/** Opens the cookie banner again, on its settings. */
export function openCookieSettings() {
  window.dispatchEvent(new Event(OPEN_EVENT));
}

export function onCookieSettings(open: () => void) {
  window.addEventListener(OPEN_EVENT, open);
  return () => window.removeEventListener(OPEN_EVENT, open);
}

export function readCookieConsent(): CookieConsent | undefined {
  try {
    const value = window.localStorage.getItem(KEY);
    return value === "all" || value === "essential" ? value : undefined;
  } catch {
    return undefined;
  }
}

export function functionalStorageAllowed() {
  return readCookieConsent() === "all";
}

export function saveCookieConsent(value: CookieConsent) {
  try {
    window.localStorage.setItem(KEY, value);
    window.localStorage.removeItem("jobhub.cookieNotice");
    if (value === "essential") FUNCTIONAL_KEYS.forEach((key) => window.localStorage.removeItem(key));
  } catch {
    // Private mode: the banner simply shows again next time.
  }
}
