import type { CandidateProfile } from "../models/candidate";
import { apiClient } from "../client";
import { mapProfile } from "./HttpCandidateRepository";

const csrf = (token: string) => ({ headers: { "X-CSRF-Token": token } });

export type AssistantField =
  | "about"
  | "desired_position"
  | "current_position"
  | "add_skill"
  | "experience_description"
  | "experience_achievements";

export interface AssistantStatus { configured: boolean; remaining: number; dailyLimit: number }
export interface AssistantJob { id: string; title: string; company: string; city?: string; category?: string; salary?: string }
export interface AssistantMatch { job: AssistantJob; reason: string }
export interface AssistantSuggestion { field: AssistantField; experience: number; title: string; reason: string; value: string }
export interface AssistantResult {
  summary: string;
  strengths: string[];
  missingSkills: string[];
  matches: AssistantMatch[];
  suggestions: AssistantSuggestion[];
  remaining: number;
}

export type ResumePartStatus = "ok" | "weak" | "remove";
export interface ResumePart { section: string; text: string; status: ResumePartStatus; issue: string; fix: string }
export interface ImprovedResume {
  headline: string;
  summary: string;
  experience: { position: string; company: string; period: string; bullets: string[] }[];
  education: { institution: string; degree: string; period: string }[];
  skills: string[];
  languages: string[];
  extra: string[];
}
/** What the resume says about the profile; only the fields it fills are set. */
export interface ProfileDraft { fields: CandidateProfile; skipped: number }
export interface ResumeCheck { verdict: string; score: number; parts: ResumePart[]; resume: ImprovedResume; profile?: ProfileDraft; remaining: number }
export interface HistoryItem { id: string; kind: "review" | "resume"; instruction: string; title: string; score?: number; createdAt: string }
export type HistoryResult = { kind: "review"; result: AssistantResult } | { kind: "resume"; result: ResumeCheck };

export type HiringStep = "offer" | "interview" | "contacted" | "in_review" | "rejected";
export interface HiringDecision { applicationId: string; step: HiringStep; score: number; reason: string; readable: boolean }
/** `left` counts applicants that did not fit into this answer; `compared` lists those that did. */
export interface HiringAnswer { reply: string; decisions: HiringDecision[]; compared: string[]; left: number; remaining: number }
export interface HiringQuestion { jobId: string; language: string; instruction: string; history: { role: "user" | "assistant"; text: string }[]; exclude: string[] }

type RawCheck = Omit<ResumeCheck, "profile"> & { profile?: Record<string, unknown> & { skipped?: number } };
type RawReview = Omit<AssistantResult, "missingSkills"> & { missing_skills: string[] };

function mapCheck(data: RawCheck): ResumeCheck {
  const { profile, ...rest } = data;
  return { ...rest, profile: profile ? { fields: mapProfile(profile), skipped: Number(profile.skipped ?? 0) } : undefined };
}

const mapReview = (data: RawReview): AssistantResult => ({ ...data, missingSkills: data.missing_skills ?? [] });

export const assistantRepository = {
  async status(): Promise<AssistantStatus> {
    const { data } = await apiClient.get<{ configured: boolean; remaining: number; daily_limit: number }>("/assistant");
    return { configured: data.configured, remaining: data.remaining, dailyLimit: data.daily_limit };
  },
  async review(language: string, instruction: string, token: string): Promise<AssistantResult> {
    const { data } = await apiClient.post<RawReview>(
      "/assistant/review",
      { language, instruction },
      // The model reads the whole resume; give it longer than the usual 30 s.
      { ...csrf(token), timeout: 170_000 },
    );
    return mapReview(data);
  },
  async checkResume(language: string, instruction: string, token: string): Promise<ResumeCheck> {
    const { data } = await apiClient.post<RawCheck>("/assistant/resume", { language, instruction }, { ...csrf(token), timeout: 170_000 });
    return mapCheck(data);
  },
  async hire({ jobId, ...question }: HiringQuestion, token: string): Promise<HiringAnswer> {
    const { data } = await apiClient.post<Omit<HiringAnswer, "decisions"> & { decisions: (Omit<HiringDecision, "applicationId"> & { application_id: string })[] }>(
      "/employer/assistant",
      { job_id: jobId, ...question },
      { ...csrf(token), timeout: 170_000 },
    );
    return { ...data, decisions: data.decisions.map(({ application_id, ...item }) => ({ ...item, applicationId: application_id })) };
  },
  async history(): Promise<HistoryItem[]> {
    const { data } = await apiClient.get<{ items: (Omit<HistoryItem, "createdAt" | "score"> & { created_at: string; score?: number | null })[] }>("/assistant/history");
    return data.items.map(({ created_at, score, ...item }) => ({ ...item, score: score ?? undefined, createdAt: created_at }));
  },
  async historyItem(id: string): Promise<HistoryResult> {
    const { data } = await apiClient.get<{ kind: "review" | "resume"; result: unknown }>(`/assistant/history/${encodeURIComponent(id)}`);
    return data.kind === "resume"
      ? { kind: "resume", result: mapCheck(data.result as RawCheck) }
      : { kind: "review", result: mapReview(data.result as RawReview) };
  },
  async deleteHistory(id: string, token: string): Promise<void> {
    await apiClient.delete(`/assistant/history/${encodeURIComponent(id)}`, csrf(token));
  },
};
