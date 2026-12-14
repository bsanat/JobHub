import { useState } from "react";
import { Building2 } from "lucide-react";
import type { JobSummary } from "../../api/models/job";
import { companyMarkFor, companyPresentationFor } from "../../lib/companyPresentation";
import { sourceKind } from "../../lib/jobSource";
import { TelegramMark } from "./SourceTag";

interface CompanyLogoProps {
  job: JobSummary;
  size?: "list" | "detail";
}

export function CompanyLogo({ job, size = "list" }: CompanyLogoProps) {
  const presentation = companyPresentationFor(job);
  const mark = companyMarkFor(presentation.name || job.company.name, presentation.logoUrl);
  const [failedUrl, setFailedUrl] = useState<string>();
  const showLogo = Boolean(mark.logoUrl && failedUrl !== mark.logoUrl);

  return (
    <span className={`company-logo company-logo--${size} company-logo--brand-${mark.brand}`} aria-hidden="true">
      {showLogo ? (
        <img
          src={mark.logoUrl}
          alt=""
          onError={() => setFailedUrl(mark.logoUrl)}
        />
      ) : sourceKind(job.source.id) === "telegram" ? (
        <TelegramMark />
      ) : (
        <Building2 size={22} />
      )}
    </span>
  );
}
