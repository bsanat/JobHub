import { useState, type FormEvent } from "react";
import { Flag } from "lucide-react";
import { useTranslation } from "react-i18next";
import { growthRepository, type ReportReason } from "../../api/http/HttpGrowthRepository";
import { Button } from "../ui/Button";
import { Modal } from "../ui/Overlays";

const reasons: ReportReason[] = ["scam", "closed", "duplicate", "other"];

/** Lets any visitor flag a vacancy; three reports hide it until a moderator decides. */
export function ReportJob({ jobId }: { jobId: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState<ReportReason>("scam");
  const [comment, setComment] = useState("");
  const [state, setState] = useState<"form" | "sending" | "done" | "error">("form");

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setState("sending");
    try {
      await growthRepository.report(jobId, reason, comment.trim());
      setState("done");
    } catch {
      setState("error");
    }
  };

  return (
    <>
      <button type="button" className="report-job__trigger" onClick={() => { setOpen(true); setState("form"); }}><Flag size={15} aria-hidden="true" />{t("report.trigger")}</button>
      <Modal open={open} onClose={() => setOpen(false)} closeLabel={t("common.close")} title={t("report.title")} description={state === "done" ? undefined : t("report.description")}>
        {state === "done" ? <p role="status">{t("report.thanks")}</p> : (
          <form className="report-job__form" onSubmit={submit}>
            <fieldset>
              <legend className="visually-hidden">{t("report.reasonLabel")}</legend>
              {reasons.map((value) => (
                <label key={value} className="report-job__reason">
                  <input type="radio" name="report-reason" value={value} checked={reason === value} onChange={() => setReason(value)} />
                  <span>{t(`report.reasons.${value}`)}</span>
                </label>
              ))}
            </fieldset>
            <label className="report-job__comment">
              <span>{t("report.commentLabel")}</span>
              <textarea maxLength={500} rows={3} value={comment} onChange={(event) => setComment(event.target.value)} />
            </label>
            {state === "error" ? <p className="alert-subscribe__error" role="alert">{t("report.error")}</p> : null}
            <Button type="submit" isLoading={state === "sending"}>{t("report.submit")}</Button>
          </form>
        )}
      </Modal>
    </>
  );
}
