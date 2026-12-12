import { useEffect } from "react";

const SITE = "JobHub";

function setMeta(name: string, content: string) {
  let tag = document.head.querySelector<HTMLMetaElement>(`meta[name="${name}"]`);
  if (!tag) {
    tag = document.createElement("meta");
    tag.name = name;
    document.head.appendChild(tag);
  }
  tag.content = content;
}

/** Sets the page title, meta description and optional schema.org JSON-LD for search engines. */
export function useSeo({ title, description, jsonLd }: { title?: string; description?: string; jsonLd?: object }) {
  const ld = jsonLd ? JSON.stringify(jsonLd) : "";
  useEffect(() => {
    if (!title) return;
    const previous = document.title;
    document.title = `${title} · ${SITE}`;
    if (description) setMeta("description", description.slice(0, 300));
    let script: HTMLScriptElement | undefined;
    if (ld) {
      script = document.createElement("script");
      script.type = "application/ld+json";
      // "<" is escaped so text from a vacancy can never close the script tag.
      script.text = ld.replace(/</g, "\\u003c");
      document.head.appendChild(script);
    }
    return () => {
      document.title = previous;
      script?.remove();
    };
  }, [title, description, ld]);
}
