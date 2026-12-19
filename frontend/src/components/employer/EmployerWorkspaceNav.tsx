import { useTranslation } from "react-i18next";
import { NavLink } from "react-router-dom";
import { employerDestinations } from "./employerNavigation";

export function EmployerWorkspaceNav({ newApplications }: { newApplications: number }) {
  const { t } = useTranslation();
  return (
    <nav className="workbench-nav" aria-label={t("employer.navLabel")}>
      {employerDestinations.map(([path, key, Icon]) => (
        <NavLink key={path} to={path} end={path === "/employer"} title={t(`employer.${key}`)}>
          <Icon size={18} aria-hidden="true" />
          <span>{t(`employer.${key}`)}</span>
          {path === "/employer/applications" && newApplications ? <b className="workbench-nav__count">{newApplications > 99 ? "99+" : newApplications}</b> : null}
        </NavLink>
      ))}
    </nav>
  );
}
