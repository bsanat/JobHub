import { useQuery } from "@tanstack/react-query";
import { Building2, ExternalLink, PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { useState, type PropsWithChildren } from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { repositories } from "../../api/repositories";
import { useAuth } from "../../app/authContext";
import { LanguageSelect } from "../i18n/LanguageSelect";
import { SiteShell } from "../../layouts/SiteShell";
import { EmployerWorkspaceNav } from "./EmployerWorkspaceNav";
import { employerDestinations } from "./employerNavigation";
import "../../styles/employer-crm.css";

const menuStorageKey = "jobhub.employerMenu";

export function EmployerWorkspaceLayout({ children, wide = false }: PropsWithChildren<{ wide?: boolean }>) {
  const { t } = useTranslation();
  const { session } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();
  const company = session?.company;
  const applications = useQuery({
    queryKey: ["employer", "applications", session?.user.id, ""],
    queryFn: () => repositories.candidate.listEmployerApplications(""),
    enabled: session?.user.role === "employer",
  });
  const newApplications = applications.data?.filter((item) => item.status === "sent").length ?? 0;
  // Every cabinet page mounts its own layout, so the choice is kept in storage.
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem(menuStorageKey) !== "open");
  const toggleMenu = () => {
    localStorage.setItem(menuStorageKey, collapsed ? "open" : "collapsed");
    setCollapsed(!collapsed);
  };
  const toggleLabel = t(collapsed ? "employer.openMenu" : "employer.collapseMenu");
  const activePath = location.pathname.startsWith("/employer/vacancies")
    ? "/employer/vacancies"
    : location.pathname;

  const brand = (
    <Link className="workbench__brand" to="/" aria-label={t("nav.homeLabel")}>
      <img src="/brand/jobhub-mark-48.png" width="32" height="32" alt="" />
      <span>obHub</span>
    </Link>
  );

  return (
    <SiteShell variant="workspace" header={false}>
      <div className={`workbench workbench--employer${wide ? " workbench--wide" : ""}${collapsed ? " workbench--collapsed" : ""} page-container`}>
        <div className="workbench__topbar">{brand}<LanguageSelect /></div>
        <aside className="workbench__sidebar">
          <div className="workbench__head">
            {brand}
            <button type="button" className="workbench__toggle" aria-expanded={!collapsed} aria-label={toggleLabel} title={toggleLabel} onClick={toggleMenu}>
              {collapsed ? <PanelLeftOpen size={19} aria-hidden="true" /> : <PanelLeftClose size={19} aria-hidden="true" />}
            </button>
          </div>
          <div className="workbench__identity" title={company?.name}>
            <span className="workbench__avatar" aria-hidden="true">
              <Building2 size={22} />
            </span>
            <div>
              <strong>{company?.name || t("common.notProvided")}</strong>
              <span>{t("auth.roles.employer")}</span>
            </div>
          </div>
          <EmployerWorkspaceNav newApplications={newApplications} />
          {company ? (
            <Link
              className="workbench__public-link"
              to={`/companies/${company.id}`}
              title={t("employer.publicCompany")}
            >
              <ExternalLink size={16} aria-hidden="true" />
              <span>{t("employer.publicCompany")}</span>
            </Link>
          ) : null}
          <LanguageSelect />
        </aside>
        <label className="workbench__mobile-nav">
          <span>{t("employer.navLabel")}</span>
          <select
            value={activePath}
            onChange={(event) => navigate(event.target.value)}
          >
            {employerDestinations.map(([path, key]) => (
              <option key={path} value={path}>
                {t(`employer.${key}`)}{path === "/employer/applications" && newApplications ? ` (${newApplications})` : ""}
              </option>
            ))}
          </select>
        </label>
        <div className="workbench__content">{children}</div>
      </div>
    </SiteShell>
  );
}
