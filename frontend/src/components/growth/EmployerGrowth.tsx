import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BadgeCheck, BarChart3 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { isAxiosError } from "axios";
import { Link } from "react-router-dom";
import { growthRepository } from "../../api/http/HttpGrowthRepository";
import { useAuth } from "../../app/authContext";
import { Button } from "../ui/Button";
import { Input } from "../ui/FormControls";
import { EmptyState, ErrorState, Skeleton } from "../ui/Feedback";

/** Views, saves, outbound clicks and applications per vacancy for the last 30 days. */
export function EmployerStats() {
  const { t } = useTranslation();
  const stats = useQuery({ queryKey: ["employer", "stats"], queryFn: growthRepository.employerStats });
  return (
    <section className="employer-stats" aria-labelledby="employer-stats-title">
      <h2 id="employer-stats-title"><BarChart3 size={18} aria-hidden="true" />{t("employerStats.title")}</h2>
      <p>{t("employerStats.lead")}</p>
      {stats.isPending ? <Skeleton className="admin-skeleton" /> : stats.isError ? (
        <ErrorState title={t("employerStats.error")} description={t("admin.loadErrorHint")} actionLabel={t("common.retry")} onAction={() => void stats.refetch()} />
      ) : !stats.data.length ? <EmptyState title={t("employerStats.empty")} description={t("employerStats.emptyHint")} /> : (
        <div className="admin-table-wrap">
          <table className="admin-table">
            <thead><tr><th>{t("employerStats.job")}</th><th>{t("employerStats.views")}</th><th>{t("employerStats.saves")}</th><th>{t("employerStats.applications")}</th><th>{t("employerStats.conversion")}</th></tr></thead>
            <tbody>
              {stats.data.map((row) => (
                <tr key={row.jobId}>
                  <td><Link to={`/employer/vacancies/${row.jobId}/applicants`}><strong>{row.title}</strong></Link></td>
                  <td>{row.views}</td>
                  <td>{row.saves}</td>
                  <td>{row.applications}</td>
                  <td>{row.views ? `${((row.applications / row.views) * 100).toFixed(1)}%` : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

const claimErrors: Record<string, string> = {
  EMAIL_DOMAIN_MISMATCH: "claim.errors.domain",
  CODE_EXPIRED: "claim.errors.expired",
  CODE_INVALID: "claim.errors.wrongCode",
  RATE_LIMITED: "claim.errors.rateLimited",
  VALIDATION_ERROR: "claim.errors.invalid",
  EMAIL_DISABLED: "claim.errors.mail",
};

/** Verify the company by a code sent to an address on the company's website domain. */
export function CompanyClaim({ verified, website }: { verified: boolean; website?: string }) {
  const { t } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [step, setStep] = useState<"email" | "code" | "done">("email");
  const [error, setError] = useState("");
  const fail = (err: unknown) => {
    const apiCode = isAxiosError(err) ? (err.response?.data as { error?: { code?: string } } | undefined)?.error?.code : undefined;
    setError(t(claimErrors[apiCode ?? ""] ?? "claim.errors.generic"));
  };
  const start = useMutation({ mutationFn: () => growthRepository.startClaim(email.trim(), session!.csrfToken), onSuccess: () => { setError(""); setStep("code"); }, onError: fail });
  const verify = useMutation({
    mutationFn: () => growthRepository.verifyClaim(code.trim(), session!.csrfToken),
    onSuccess: async () => { setError(""); setStep("done"); await client.invalidateQueries({ queryKey: ["employer-company"] }); },
    onError: fail,
  });
  if (verified || step === "done") {
    return <section className="company-claim company-claim--done" role="status"><BadgeCheck size={20} aria-hidden="true" /><p>{t("claim.verified")}</p></section>;
  }
  const domain = website ? (() => { try { return new URL(website).hostname.replace(/^www\./, ""); } catch { return ""; } })() : "";
  return (
    <section className="company-claim" aria-labelledby="company-claim-title">
      <h2 id="company-claim-title"><BadgeCheck size={18} aria-hidden="true" />{t("claim.title")}</h2>
      <p>{domain ? t("claim.lead", { domain }) : t("claim.needWebsite")}</p>
      {domain && step === "email" ? (
        <form onSubmit={(event: FormEvent) => { event.preventDefault(); start.mutate(); }}>
          <Input label={t("claim.emailLabel")} type="email" required placeholder={`hr@${domain}`} value={email} onChange={(event) => setEmail(event.target.value)} />
          <Button type="submit" isLoading={start.isPending}>{t("claim.sendCode")}</Button>
        </form>
      ) : null}
      {step === "code" ? (
        <form onSubmit={(event: FormEvent) => { event.preventDefault(); verify.mutate(); }}>
          <Input label={t("claim.codeLabel", { email })} inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} required value={code} onChange={(event) => setCode(event.target.value)} />
          <Button type="submit" isLoading={verify.isPending}>{t("claim.verify")}</Button>
          <button type="button" className="text-link" onClick={() => setStep("email")}>{t("claim.changeEmail")}</button>
        </form>
      ) : null}
      {error ? <p className="alert-subscribe__error" role="alert">{error}</p> : null}
    </section>
  );
}
