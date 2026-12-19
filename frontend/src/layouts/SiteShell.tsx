import { CookieNotice } from "../components/legal/CookieNotice";
import { openCookieSettings } from "../lib/cookieConsent";
import { legalLanguage, legalUi } from "../legal/ui";
import { BriefcaseBusiness, Building2, FileText, MapPin, UserRound, SlidersHorizontal } from "lucide-react";
import { useEffect, type PropsWithChildren } from "react";
import { useTranslation } from "react-i18next";
import { Link, NavLink, useLocation, useNavigate } from "react-router-dom";
import { useAuth } from "../app/authContext";
import { LanguageSelect } from "../components/i18n/LanguageSelect";
import { UserAvatar } from "../components/candidate/UserAvatar";
import { CitySelect } from "../components/location/CitySelect";
import { isCityId } from "../lib/cities";
import { setSearchCityPreference, usePreferredSearchCity } from "../lib/searchCityPreference";

type Language = "kk" | "ru";

export function SiteShell({ children, variant = "default" }: PropsWithChildren<{ variant?: "default" | "landing" | "workspace" }>) {
  const { t, i18n } = useTranslation();
  const auth = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const preferredCity = usePreferredSearchCity();
  const language = supportedLanguage(i18n.language);

  useEffect(() => {
    document.documentElement.lang = language;
  }, [language]);
  const urlCity = location.pathname === "/jobs" ? new URLSearchParams(location.search).get("city") : null;
  const selectedCity = isCityId(urlCity) ? urlCity : preferredCity;
  const changeCity = (value: string) => {
    const city = isCityId(value) ? value : undefined;
    setSearchCityPreference(city);
    if (location.pathname === "/jobs") {
      const params = new URLSearchParams(location.search);
      if (city) params.set("city", city); else params.delete("city");
      params.delete("page");
      void navigate({ pathname: "/jobs", search: params.toString() });
    }
  };

  return (
    <div className={`site-shell site-shell--${variant}`}>
      <a className="skip-link" href="#main-content">
        {t("common.skipToContent")}
      </a>
      <header className={`site-header site-header--${variant}`}>
        <div className="page-container site-header__inner">
          <Link className="brand" to="/" aria-label={t("nav.homeLabel")}>
            <img
              className="brand__logo"
              src="/brand/jobhub-logo.webp"
              width="300"
              height="94"
              alt=""
            />
            <img
              className="brand__mark"
              src="/brand/jobhub-mark-48.png"
              width="48"
              height="48"
              alt=""
            />
          </Link>
          <nav className="site-nav" aria-label={t("nav.primaryLabel")}>
            <NavLink to="/jobs">{t("nav.jobs")}</NavLink>
            <NavLink to="/companies">{t("nav.companies")}</NavLink>
            <NavLink to="/students">{t("nav.students")}</NavLink>
            {auth.session?.user.role === "admin" ? (
              <NavLink to="/admin">{t("nav.admin")}</NavLink>
            ) : null}
          </nav>
          <div className="site-header__actions">
            <span className="site-nav__location"><MapPin size={16} aria-hidden="true" /><CitySelect className="header-city-select" compact label={t("nav.location")} anyLabel={t("jobs.anyLocation")} value={selectedCity} onChange={changeCity} /></span>
            <LanguageSelect />
            {auth.isLoading ? (
              <span className="auth-loading-pill" aria-hidden="true">
                <span />
                <span />
              </span>
            ) : auth.session ? (
              <Link
                className="candidate-menu-link"
                to={
                  auth.session.user.role === "job_seeker"
                    ? "/profile"
                    : auth.session.user.role === "employer" ? "/employer" : "/account"
                }
              >
                <UserAvatar fullName={auth.session.user.fullName} size="sm" />
                <strong>{auth.session.user.fullName}</strong>
              </Link>
            ) : (
              <>
                <Link className="auth-link" to="/login">
                  {t("nav.login")}
                </Link>
                <Link className="auth-link auth-link--primary" to="/register">
                  {t("nav.register")}
                </Link>
              </>
            )}
          </div>
        </div>
      </header>
      <main id="main-content">{children}</main>
      <footer className={`site-footer site-footer--${variant}`}>
        <div className="page-container site-footer__inner">
          <div className="site-footer__brand-block">
            <Link className="brand brand--small" to="/" aria-label={t("nav.homeLabel")}>
              <img className="brand__logo" src="/brand/jobhub-logo.webp" width="300" height="94" alt="" />
            </Link>
            <p>{t("footer.description")}</p>
            <span className="site-footer__location"><MapPin size={16} aria-hidden="true" />{t("footer.market")}</span>
          </div>
          <div className="site-footer__links" aria-label={t("footer.label")}>
            <nav className="site-footer__group" aria-label={t("footer.explore")}>
              <h2>{t("footer.explore")}</h2>
              <Link to="/jobs"><BriefcaseBusiness size={17} aria-hidden="true" />{t("nav.jobs")}</Link>
              <Link to="/companies"><Building2 size={17} aria-hidden="true" />{t("nav.companies")}</Link>
              <Link to="/students"><UserRound size={17} aria-hidden="true" />{t("nav.students")}</Link>
            </nav>
            <nav className="site-footer__group" aria-label={t("footer.information")}>
              <h2>{t("footer.information")}</h2>
              <a href="/brandguide.html"><FileText size={17} aria-hidden="true" />{t("footer.brandGuide")}</a>
              <Link to="/privacy"><FileText size={17} aria-hidden="true" />{t("footer.privacy")}</Link>
              <Link to="/terms"><FileText size={17} aria-hidden="true" />{t("footer.terms")}</Link>
              <Link to="/cookies"><FileText size={17} aria-hidden="true" />{legalUi[legalLanguage(i18n.language)].cookiesLink}</Link>
              <button type="button" onClick={openCookieSettings}><SlidersHorizontal size={17} aria-hidden="true" />{legalUi[legalLanguage(i18n.language)].preferences}</button>
            </nav>
          </div>
          <div className="site-footer__bottom"><p>{t("footer.copyright", { year: new Date().getFullYear() })}</p></div>
        </div>
      </footer>
      <CookieNotice />
    </div>
  );
}

function supportedLanguage(language: string): Language {
  return language === "ru" ? "ru" : "kk";
}
