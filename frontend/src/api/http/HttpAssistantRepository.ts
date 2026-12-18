import { apiClient } from "../client";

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

export const assistantRepository = {
  async status(): Promise<AssistantStatus> {
    const { data } = await apiClient.get<{ configured: boolean; remaining: number; daily_limit: number }>("/assistant");
    return { configured: data.configured, remaining: data.remaining, dailyLimit: data.daily_limit };
  },
  async review(language: string, instruction: string, token: string): Promise<AssistantResult> {
    const { data } = await apiClient.post<Omit<AssistantResult, "missingSkills"> & { missing_skills: string[] }>(
      "/assistant/review",
      { language, instruction },
      // The model reads the whole resume; give it longer than the usual 30 s.
      { ...csrf(token), timeout: 170_000 },
    );
    return { ...data, missingSkills: data.missing_skills };
  },
};
