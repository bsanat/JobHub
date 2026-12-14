export type WorkMode = "remote" | "hybrid" | "on_site";
export type EmploymentType =
  | "full_time"
  | "part_time"
  | "contract"
  | "temporary"
  | "internship";
export type ExperienceLevel =
  | "no_experience"
  | "junior"
  | "middle"
  | "senior"
  | "lead";
export type PublicationStatus = "draft" | "published" | "paused" | "closed";
export type JobSort = "newest" | "oldest";

export interface SalaryRange {
  min: number;
  max?: number;
  currency: string;
  period: "month" | "year";
}

export interface CompanySummary {
  id?: string;
  name: string;
  logoUrl?: string;
  verified: boolean;
}

export interface JobSource {
  id: string;
  name: string;
  type: "native" | "external";
  url?: string;
  upstreamName?: string;
}

export interface JobApplication {
  method: "internal" | "external";
  ctaUrl?: string;
}

export interface JobSummary {
  id: string;
  title: string;
  company: CompanySummary;
  location: string;
  cityId?: string;
  workMode?: WorkMode;
  employmentType?: EmploymentType | string;
  experienceLevel?: ExperienceLevel;
  category?: string;
  responsibilities?: string;
  requirements?: string;
  niceToHave?: string;
  salary?: SalaryRange;
  salaryRaw?: string;
  postedAt?: string;
  firstSeenAt?: string;
  /** Raised to the top of the feed by a moderator. */
  promoted?: boolean;
  /** Set when this posting is a copy; points to the one the feed lists. */
  canonicalJobId?: string;
  /** Other places publishing the same vacancy. */
  alsoPublishedOn?: { sourceName: string; url: string }[];
  lastSeenAt?: string;
  lastSyncedAt?: string;
  externalPublishedAt?: string;
  externalUpdatedAt?: string;
  externalExpiresAt?: string;
  expiresAt?: string;
  publishedAt?: string;
  createdAt?: string;
  updatedAt?: string;
  publicationStatus?: PublicationStatus;
  moderationStatus?: "approved" | "pending" | "rejected";
  benefits?: string[];
  tags: string[];
  summary: string;
  isSaved: boolean;
  descriptionKind?: "full" | "snippet";
  source: JobSource;
  application: JobApplication;
}

export interface NativeJobInput {
  title: string;
  category: string;
  description: string;
  responsibilities: string;
  requirements: string;
  niceToHave?: string;
  skills: string[];
  cityId: string;
  workMode: WorkMode;
  employmentType: EmploymentType;
  experienceLevel: ExperienceLevel;
  salaryMin?: number;
  salaryMax?: number;
  salaryCurrency?: string;
  salaryPeriod?: string;
  salaryVisible: boolean;
  benefits: string[];
  expiresAt?: string;
}

export interface JobSearchParams {
  query?: string;
  region?: "kazakhstan" | "international";
  city?: string;
  preferredCity?: string;
  workModes?: WorkMode[];
  salaryMin?: number;
  currency?: "KZT" | "USD" | "EUR";
  salaryMax?: number;
  experience?: ExperienceLevel;
  employment?: EmploymentType;
  datePosted?: "24h" | "3d" | "7d" | "30d";
  sort?: JobSort;
  page?: number;
  pageSize?: number;
}

export interface JobSearchResponse {
  items: JobSummary[];
  page: number;
  pageSize: number;
  total: number;
  totalPages: number;
}
