import { useState } from "react";
import { History } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { clearRecentJobs, readRecentJobs } from "../../lib/recentJobs";

export function RecentJobs() {
  const { t } = useTranslation();
  const [items, setItems] = useState(readRecentJobs);
  if (!items.length) return null;
  return (
    <section className="recent-jobs page-container" aria-labelledby="recent-jobs-title">
      <div className="recent-jobs__head">
        <h2 id="recent-jobs-title"><History size={18} aria-hidden="true" />{t("recent.title")}</h2>
        <button type="button" onClick={() => { clearRecentJobs(); setItems([]); }}>{t("recent.clear")}</button>
      </div>
      <ul>{items.map((job) => <li key={job.id}><Link to={`/jobs/${job.id}`}><strong>{job.title}</strong>{job.company ? <small>{job.company}</small> : null}</Link></li>)}</ul>
    </section>
  );
}
