import type { Interval, PayMethod } from "./types";

// A paid plan picked on the home page, remembered on this device until payment, so the
// confirm page can start with it. Nothing personal: just "month"/"year" and a method.
const KEY = "plan-choice";

export interface Choice {
  interval?: Interval;
  method?: PayMethod;
}

export function saveChoice(c: Choice): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(c));
  } catch {
    // Storage can be blocked; the confirm page then just asks.
  }
}

export function loadChoice(): Choice {
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) ?? "{}") as Choice;
    return {
      interval: raw.interval === "month" || raw.interval === "year" ? raw.interval : undefined,
      method: raw.method === "card" || raw.method === "mobile_money" ? raw.method : undefined,
    };
  } catch {
    return {};
  }
}

export function clearChoice(): void {
  try {
    localStorage.removeItem(KEY);
  } catch {
    // fine
  }
}
