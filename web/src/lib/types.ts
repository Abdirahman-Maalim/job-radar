// The shapes the Go API accepts and returns. Keep in step with internal/signup and
// internal/billing: a typo here is a compile error instead of a rejected form.
export type ServiceType = "translation" | "interpreting" | "transcription" | "ai_training";
export type WorkType = "freelance" | "full_time" | "part_time";
export type WorkMode = "remote" | "onsite" | "hybrid";
export type Frequency = "instant" | "daily" | "weekly";
export type Interval = "month" | "year";
export type PayMethod = "card" | "mobile_money";

export interface LanguagePair {
  source: string;
  target: string;
}

export interface SignupRequest {
  name: string;
  email: string;
  service_types: ServiceType[];
  language_pairs: LanguagePair[];
  work_types: WorkType[];
  work_modes: WorkMode[];
  country: string;
  city: string;
  work_countries: string[];
  alert_frequency: Frequency;
  consent: boolean;
}

export interface ConfirmResponse {
  status: "confirmed";
  manage_token?: string;
}

export interface CheckoutRequest {
  interval: Interval;
  method: PayMethod;
}

/** The API's error shapes: field errors on 400, or one message. */
export interface ApiErrors {
  errors?: Record<string, string>;
  error?: string;
}

/** GET /api/preferences. The plan fields are read-only: set by payments, never by PUT. */
export interface Preferences {
  email: string;
  name: string;
  status: "active" | "unsubscribed";
  service_types: ServiceType[];
  language_pairs: LanguagePair[];
  work_types: WorkType[];
  work_modes: WorkMode[];
  country: string;
  city: string;
  work_countries: string[];
  alert_frequency: Frequency;
  plan: "free" | "paid";
  paid_until?: string;
  max_language_pairs: number;
  upgrade_available: boolean;
}

/** Countries whose people may pay with mobile money (M-Pesa); the API enforces the same. */
export const MOBILE_MONEY_COUNTRIES: readonly string[] = ["KE"];
