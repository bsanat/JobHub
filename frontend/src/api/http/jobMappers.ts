import type { JobSummary, SalaryRange } from "../models/job";
import type { JobCardDto, JobDto } from "./dto/jobDto";

export function mapJobCardDto(dto: JobCardDto): JobSummary {
  const salary: SalaryRange | undefined = dto.salary_visible !== false && dto.salary_min != null && dto.salary_currency && (dto.salary_period === "month" || dto.salary_period === "year")
    ? { min: dto.salary_min, max: dto.salary_max, currency: dto.salary_currency, period: dto.salary_period }
    : undefined;
  return {
    id: dto.id,
    title: dto.title,
    company: { id: dto.company.id ?? undefined, name: dto.company.name, logoUrl: dto.company.logo_url, verified: dto.company.verified },
    location: dto.location,
    cityId: dto.city_id,
    workMode: dto.work_mode,
    employmentType: dto.employment_type,
    category: dto.category,
    salary,
    salaryRaw: dto.salary_raw,
    postedAt: dto.posted_at,
    firstSeenAt: dto.first_seen_at,
    promoted: dto.promoted ?? false,
    tags: [],
    summary: dto.summary,
    isSaved: false,
    source: { id: dto.source.id, name: dto.source.name, type: dto.source.type },
    application: { method: dto.source.type === "native" ? "internal" : "external" },
  };
}

export function mapJobDto(dto: JobDto): JobSummary {
  return {
    id: dto.id,
    title: dto.title,
    company: {
      id: dto.company.id ?? undefined,
      name: dto.company.name,
      logoUrl: dto.company.logo_url,
      verified: dto.company.verified,
    },
    location: dto.location,
    cityId: dto.city_id,
    workMode: dto.work_mode,
    employmentType: dto.employment_type,
    experienceLevel: dto.experience_level,
    category: dto.category,
    responsibilities: dto.responsibilities,
    requirements: dto.requirements,
    niceToHave: dto.nice_to_have,
    salary:
      dto.salary ??
      (dto.salary_visible !== false &&
      dto.salary_min != null &&
      dto.salary_currency &&
      (dto.salary_period === "month" || dto.salary_period === "year")
        ? {
            min: dto.salary_min,
            max: dto.salary_max,
            currency: dto.salary_currency,
            period: dto.salary_period,
          }
        : undefined),
    salaryRaw: dto.salary_raw,
    postedAt: dto.posted_at,
    firstSeenAt: dto.first_seen_at,
    promoted: dto.promoted ?? false,
    canonicalJobId: dto.canonical_job_id,
    alsoPublishedOn: dto.also_published_on?.map((item) => ({ sourceName: item.source_name, url: item.url })),
    lastSeenAt: dto.last_seen_at,
    lastSyncedAt: dto.last_synced_at,
    externalPublishedAt: dto.external_published_at,
    externalUpdatedAt: dto.external_updated_at,
    externalExpiresAt: dto.external_expires_at,
    expiresAt: dto.expires_at,
    publishedAt: dto.published_at,
    createdAt: dto.created_at,
    updatedAt: dto.updated_at,
    publicationStatus: dto.publication_status,
    moderationStatus: dto.moderation_status,
    benefits: dto.benefits ?? [],
    tags: dto.skills ?? dto.tags ?? [],
    summary: dto.summary,
    isSaved: dto.is_saved ?? false,
    descriptionKind: dto.description_kind,
    source: {
      id: dto.source.id,
      name: dto.source.name,
      type: dto.source.type,
      url: dto.source.url,
      upstreamName: dto.source.upstream_name,
    },
    application: {
      method: dto.application.method,
      ctaUrl: dto.application.cta_url,
    },
  };
}
