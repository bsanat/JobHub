import { formatDate } from "../lib/formatDate";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, FileText, RefreshCw, Trash2, Upload } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router-dom";
import { repositories } from "../api/repositories";
import { useAuth } from "../app/authContext";
import { CandidateWorkspaceLayout } from "../components/candidate/CandidateWorkspaceLayout";
import { Button } from "../components/ui/Button";
import { ErrorState, Skeleton } from "../components/ui/Feedback";
import { useToast } from "../components/ui/useToast";
import { JobPreferencesSection } from "./JobPreferencesPage";

export function ResumePage() {
  const maxResumeMiB = import.meta.env.PROD ? 4 : 10;
  const maxResumeBytes = maxResumeMiB * 1024 * 1024;
  const { t, i18n } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const toast = useToast();
  const location = useLocation();
  const fileRef = useRef<HTMLInputElement>(null);
  const [isDownloading, setIsDownloading] = useState(false);
  const profile = useQuery({
    queryKey: ["candidate-profile"],
    queryFn: () => repositories.candidate.getProfile(),
  });
  useEffect(() => {
    if (profile.data && location.hash === "#preferences") {
      requestAnimationFrame(() =>
        document.getElementById("preferences")?.scrollIntoView(),
      );
    }
  }, [location.hash, profile.data]);
  const upload = useMutation({
    mutationFn: (file: File) =>
      repositories.candidate.uploadResume(file, session!.csrfToken),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["candidate-profile"] });
      toast.showToast({ title: t("resume.uploaded") });
    },
    onError: () =>
      toast.showToast({ tone: "error", title: t("resume.uploadError") }),
  });
  const remove = useMutation({
    mutationFn: () => repositories.candidate.deleteResume(session!.csrfToken),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["candidate-profile"] });
      toast.showToast({ title: t("resume.deleted") });
    },
    onError: () =>
      toast.showToast({ tone: "error", title: t("resume.deleteError") }),
  });

  const chooseFile = (files: FileList | null) => {
    const file = files?.[0];
    if (fileRef.current) fileRef.current.value = "";
    if (!file || upload.isPending || remove.isPending) return;
    if (file.type !== "application/pdf" || file.size > maxResumeBytes) {
      toast.showToast({
        tone: "error",
        title:
          file.size > maxResumeBytes
            ? t("resume.tooLarge", { limit: maxResumeMiB })
            : t("resume.pdfOnly"),
      });
      return;
    }
    upload.mutate(file);
  };
  const download = async () => {
    if (isDownloading) return;
    setIsDownloading(true);
    try {
      const blob = await repositories.candidate.downloadOwnResume();
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = profile.data?.resume?.originalFilename ?? "resume.pdf";
      link.click();
      URL.revokeObjectURL(url);
    } catch {
      toast.showToast({ tone: "error", title: t("resume.downloadError") });
    } finally {
      setIsDownloading(false);
    }
  };

  return (
    <CandidateWorkspaceLayout>
      <section className="workspace-page" aria-labelledby="resume-page-title">
        <header className="workbench-page-header">
          <div>
            <h1 id="resume-page-title">{t("workspace.nav.resume")}</h1>
          </div>
        </header>
        {profile.isPending ? (
          <Skeleton className="detail-skeleton__body" />
        ) : null}
        {profile.isError ? (
          <ErrorState
            title={t("profile.loadErrorTitle")}
            description={t("profile.loadErrorDescription")}
            actionLabel={t("common.retry")}
            onAction={() => void profile.refetch()}
          />
        ) : null}
        {profile.data ? (
          <>
            <section
              id="resume"
              className="profile-section"
              aria-labelledby="resume-section-title"
            >
              <header>
                <h2 id="resume-section-title">
                  {t("candidateLists.resumeFile")}
                </h2>
              </header>
              <div className="profile-section__body">
                <input
                  ref={fileRef}
                  className="visually-hidden"
                  type="file"
                  aria-label={t("resume.upload")}
                  accept="application/pdf,.pdf"
                  onChange={(event) => chooseFile(event.target.files)}
                />
                {profile.data.resume ? (
                  <div className="resume-row">
                    <span className="resume-pdf-mark" aria-hidden="true">
                      <FileText size={22} strokeWidth={1.75} />
                      <span>PDF</span>
                    </span>
                    <div>
                      <strong>{profile.data.resume.originalFilename}</strong>
                      <span>
                        {formatBytes(profile.data.resume.sizeBytes)} ·{" "}
                        {formatDate(
                          profile.data.resume.uploadedAt,
                          i18n.language,
                        )}{" "}
                        · {t(`resume.statuses.${profile.data.resume.status}`)}
                      </span>
                    </div>
                    <div>
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        className="resume-icon-button"
                        aria-label={t("resume.download")}
                        data-tip={t("resume.download")}
                        leadingIcon={<Download size={17} />}
                        isLoading={isDownloading}
                        disabled={remove.isPending || upload.isPending}
                        onClick={() => void download()}
                      >
                      </Button>
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        className="resume-icon-button"
                        aria-label={t("resume.replace")}
                        data-tip={t("resume.replace")}
                        leadingIcon={<RefreshCw size={17} />}
                        isLoading={upload.isPending}
                        disabled={remove.isPending || isDownloading}
                        onClick={() => fileRef.current?.click()}
                      >
                      </Button>
                      <Button
                        type="button"
                        variant="danger"
                        size="sm"
                        className="resume-icon-button"
                        aria-label={t("resume.delete")}
                        data-tip={t("resume.delete")}
                        leadingIcon={<Trash2 size={17} />}
                        isLoading={remove.isPending}
                        disabled={upload.isPending || isDownloading}
                        onClick={() =>
                          window.confirm(t("resume.deleteConfirm")) &&
                          remove.mutate()
                        }
                      >
                      </Button>
                    </div>
                  </div>
                ) : (
                  <div className="resume-upload">
                    <span className="candidate-row-mark" aria-hidden="true">
                      <FileText size={22} />
                    </span>
                    <div>
                      <strong>{t("resume.emptyTitle")}</strong>
                      <p>{t("resume.emptyDescription")}</p>
                    </div>
                    <Button
                      type="button"
                      leadingIcon={<Upload size={17} />}
                      isLoading={upload.isPending}
                      onClick={() => fileRef.current?.click()}
                    >
                      {t("resume.upload")}
                    </Button>
                  </div>
                )}
              </div>
            </section>
            <JobPreferencesSection profile={profile.data} />
          </>
        ) : null}
      </section>
    </CandidateWorkspaceLayout>
  );
}

function formatBytes(value: number) {
  return `${(value / 1024 / 1024).toFixed(1)} MB`;
}

