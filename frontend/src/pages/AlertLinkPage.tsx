import { useEffect, useRef, useState } from "react";
import { BellOff, BellRing } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router-dom";
import { growthRepository } from "../api/http/HttpGrowthRepository";
import { JobHubLoader } from "../components/ui/JobHubLoader";
import { SiteShell } from "../layouts/SiteShell";

/** Landing for the links in alert emails: confirm a subscription or stop it in one click. */
export function AlertLinkPage({ action }: { action: "confirm" | "unsubscribe" }) {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const value = params.get(action === "confirm" ? "code" : "token") ?? "";
  const [state, setState] = useState<"working" | "done" | "error">(value ? "working" : "error");
  const started = useRef(false);
  useEffect(() => {
    if (!value || started.current) return;
    started.current = true;
    const run = action === "confirm" ? growthRepository.confirmAlert(value) : growthRepository.unsubscribe(value);
    run.then(() => setState("done"), () => setState("error"));
  }, [action, value]);
  const Icon = action === "confirm" ? BellRing : BellOff;
  return (
    <SiteShell>
      <div className="page-container alert-link-page">
        {state === "working" ? <JobHubLoader /> : (
          <div className="alert-link-page__card" role="status">
            <Icon size={28} aria-hidden="true" />
            <h1>{t(`alerts.${action}.${state}Title`)}</h1>
            <p>{t(`alerts.${action}.${state}Text`)}</p>
            <Link className="text-link" to="/jobs">{t("alerts.toJobs")}</Link>
          </div>
        )}
      </div>
    </SiteShell>
  );
}
