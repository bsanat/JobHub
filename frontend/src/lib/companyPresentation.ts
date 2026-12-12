import type { JobSummary } from "../api/models/job";

export interface CompanyPresentation {
  name: string;
  logoUrl?: string;
  websiteUrl?: string;
}

export interface CompanyMark {
  brand: string;
  initials: string;
  logoUrl?: string;
}

const sourcePresentations: Record<string, CompanyPresentation> = {
  "kcell:careers": {
    name: "Kcell",
    logoUrl: "/company-logos/kcell.svg",
    websiteUrl: "https://kcell.kz",
  },
  "airastana:careers": {
    name: "Air Astana",
    logoUrl: "/company-logos/air-astana.svg",
    websiteUrl: "https://airastana.com",
  },
  "halyk:careers": {
    name: "Halyk Bank",
    logoUrl: "/company-logos/halyk-bank.svg",
    websiteUrl: "https://halykbank.kz",
  },
  "technodom:careers": {
    name: "Technodom",
    logoUrl: "/company-logos/technodom.svg",
    websiteUrl: "https://www.technodom.kz",
  },
  "kolesa:careers": {
    name: "Kolesa Group",
    logoUrl: "/company-logos/kolesa-group.svg",
    websiteUrl: "https://kolesa.group",
  },
};

Object.assign(sourcePresentations, {
  "careers:kaspi": { name: "Kaspi.kz", logoUrl: "/company-logos/kaspi.png", websiteUrl: "https://kaspi.kz" },
  "careers:halyk": sourcePresentations["halyk:careers"],
  "careers:kolesa": sourcePresentations["kolesa:careers"],
});

// Job boards append team names to the employer ("Wolt - English"); show the brand.
const canonicalNames: Record<string, string> = {
  "wolt - english": "Wolt", "wolt high volume": "Wolt", "bosch group": "Bosch", "yandex": "Яндекс", "kaspi": "Kaspi.kz", "halyk": "Halyk Bank",
};

export function companyPresentationFor(job: JobSummary): CompanyPresentation {
  const name = canonicalNames[job.company.name.trim().toLocaleLowerCase()] ?? job.company.name;
  return sourcePresentations[job.source.id] ?? { name, logoUrl: job.company.logoUrl };
}

/** Known employers with a short description (i18n key companies.aboutCompanies.<key>) and their site. */
const companyProfiles: Record<string, { key: string; websiteUrl: string }> = {
  "kaspi.kz": { key: "kaspi", websiteUrl: "https://kaspi.kz" },
  "halyk bank": { key: "halyk", websiteUrl: "https://halykbank.kz" },
  "kolesa group": { key: "kolesa", websiteUrl: "https://kolesa.group" },
  wolt: { key: "wolt", websiteUrl: "https://wolt.com/ru/kaz" },
  binance: { key: "binance", websiteUrl: "https://www.binance.com" },
  aleph: { key: "aleph", websiteUrl: "https://alephholding.com" },
  bosch: { key: "bosch", websiteUrl: "https://www.bosch.kz" },
  abbvie: { key: "abbvie", websiteUrl: "https://www.abbvie.com" },
  "яндекс": { key: "yandex", websiteUrl: "https://yandex.kz/jobs" },
  "air astana": { key: "airastana", websiteUrl: "https://airastana.com" },
  kcell: { key: "kcell", websiteUrl: "https://kcell.kz" },
  technodom: { key: "technodom", websiteUrl: "https://www.technodom.kz" },
};

export function companyProfileFor(name: string) {
  return companyProfiles[name.trim().toLocaleLowerCase()];
}

const wordmarkCompanies: Record<string, { brand: string; initials: string }> = {
  "kaspi.kz": { brand: "kaspi", initials: "K" },
  kaspi: { brand: "kaspi", initials: "K" },
  "kaspi bank": { brand: "kaspi", initials: "K" },
  "air astana": { brand: "air-astana", initials: "AA" },
  "air astana group": { brand: "air-astana", initials: "AA" },
  halyk: { brand: "halyk", initials: "H" },
  "halyk bank": { brand: "halyk", initials: "H" },
  kcell: { brand: "kcell", initials: "K" },
  "kcell jsc": { brand: "kcell", initials: "K" },
  "forte bank": { brand: "forte", initials: "F" },
  fortebank: { brand: "forte", initials: "F" },
  "freedom bank": { brand: "freedom", initials: "F" },
  "freedom holding": { brand: "freedom", initials: "F" },
  freedom: { brand: "freedom", initials: "F" },
  "kolesa group": { brand: "kolesa", initials: "KG" },
  technodom: { brand: "technodom", initials: "T" },
  "bi group": { brand: "bi", initials: "BI" },
  magnum: { brand: "magnum", initials: "M" },
  "bank centercredit": { brand: "bcc", initials: "BCC" },
  "qazaqstan investment corporation": { brand: "qic", initials: "QIC" },
  kazmunaygas: { brand: "kmg", initials: "KMG" },
  kegoc: { brand: "kegoc", initials: "K" },
  "alatau city bank": { brand: "alatau", initials: "ACB" },
  kazakhtelecom: { brand: "kazakhtelecom", initials: "KT" },
  "astana hub": { brand: "astana-hub", initials: "AH" },
  sulpak: { brand: "sulpak", initials: "S" },
};

/** Prefer bundled official assets so cards do not depend on remote image hosts. */
export function companyMarkFor(name: string, logoUrl?: string): CompanyMark {
  const normalized = name.trim().toLocaleLowerCase();
  const assets: Record<string, string> = {
    "air astana": "air-astana.svg", "air astana group": "air-astana-group.png",
    "kaspi.kz": "kaspi.png", kaspi: "kaspi.png", "kaspi bank": "kaspi.png",
    halyk: "halyk-bank.svg", "halyk bank": "halyk-bank.svg",
    kcell: "kcell.svg", "kcell jsc": "kcell.svg",
    "forte bank": "forte.ico", fortebank: "forte.ico",
    freedom: "freedom.svg", "freedom bank": "freedom.svg", "freedom holding": "freedom.svg",
    "kolesa group": "kolesa-group.svg",
    technodom: "technodom.svg", magnum: "magnum.ico", beeline: "beeline.svg", "beeline kazakhstan": "beeline.svg", kazpost: "kazpost.ico", "қазпошта": "kazpost.ico",
    "bank centercredit": "bank-centercredit.svg", "qazaqstan investment corporation": "qic.svg",
    kazmunaygas: "kazmunaygas.png", kegoc: "kegoc-logo.png", "alatau city bank": "alatau-city-bank.svg",
    kazakhtelecom: "kazakhtelecom.png", "astana hub": "astana-hub.svg", sulpak: "sulpak.png",
    wolt: "wolt.png", binance: "binance.ico", aleph: "aleph.png", bosch: "bosch.svg", "яндекс": "yandex.png", yandex: "yandex.png",
    "init ag": "init-ag.png", sfeir: "sfeir.png", "its gruppe": "its-gruppe.png", camunda: "camunda.svg", nuuenergy: "nuuenergy.webp",
  };
  return { brand: wordmarkCompanies[normalized]?.brand ?? "default", initials: "", logoUrl: assets[normalized] ? `/company-logos/${assets[normalized]}` : logoUrl };
}

export function companyInitials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  return words.slice(0, 2).map((word) => word[0]).join("").toLocaleUpperCase() || "?";
}
