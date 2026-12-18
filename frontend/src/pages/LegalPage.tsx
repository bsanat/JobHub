import { ArrowLeft } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { SiteShell } from "../layouts/SiteShell";
import { legalDocuments, type LegalDocumentKey } from "../legal/documents";
import { legalLanguage, legalUi } from "../legal/ui";
import "./legal.css";

export function LegalPage({ document }: { document: LegalDocumentKey }) {
  const { i18n } = useTranslation();
  const language = legalLanguage(i18n.language);
  const doc = legalDocuments[language][document];

  return (
    <SiteShell>
      <article className="legal-page page-container">
        <Link className="legal-page__back" to="/">
          <ArrowLeft size={17} aria-hidden="true" />
          {legalUi[language].back}
        </Link>
        <header className="legal-page__header">
          <h1>{doc.title}</h1>
          <p>{doc.updated}</p>
          <div className="legal-page__intro">{doc.intro}</div>
        </header>
        {doc.sections.map((section) => (
          <section className="legal-page__section" key={section.title}>
            <h2>{section.title}</h2>
            {section.text ? <p>{section.text}</p> : null}
            {section.items ? <ul>{section.items.map((item) => <li key={item}>{item}</li>)}</ul> : null}
            {section.cookies ? (
              <div className="legal-page__table-wrap">
                <table className="legal-page__table">
                  <thead>
                    <tr>{section.cookies.headers.map((header) => <th key={header} scope="col">{header}</th>)}</tr>
                  </thead>
                  <tbody>
                    {section.cookies.rows.map((row) => (
                      <tr key={row.name}>
                        <td><code>{row.name}</code></td>
                        <td>{row.purpose}</td>
                        <td>{row.lifetime}</td>
                        <td>{row.kind}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : null}
          </section>
        ))}
      </article>
    </SiteShell>
  );
}
