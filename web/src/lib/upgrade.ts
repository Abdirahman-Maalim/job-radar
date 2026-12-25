import { api, isPaystackURL } from "./api";
import { ChipGroup } from "./chips";
import { clearChoice, loadChoice } from "./choice";
import type { CheckoutRequest, Interval, PayMethod } from "./types";

/**
 * The plan and payment choice (templates/partials.html "upgrade-choice") inside box.
 * mobileMoney is true when the person lives in Kenya, by the country they gave us: they
 * pay with M-Pesa in shillings. Everyone else pays by card in dollars. The API checks the
 * same before it takes any money.
 */
export function offerUpgrade(box: HTMLElement, token: string, mobileMoney: boolean, paidUntil = ""): void {
  const plan = ChipGroup.find<Interval>(box, "plan");
  const method = ChipGroup.find<PayMethod>(box, "method");
  box.querySelector<HTMLButtonElement>('[data-value="mobile_money"]')!.hidden = !mobileMoney;
  box.querySelector<HTMLButtonElement>('[data-value="card"]')!.hidden = mobileMoney;
  box.querySelectorAll<HTMLElement>("[data-usd]").forEach((s) => {
    s.textContent = (mobileMoney ? s.dataset.kes : s.dataset.usd) ?? "";
  });
  const pay = box.querySelector<HTMLButtonElement>("#pay")!;
  const hint = box.querySelector<HTMLElement>("#method-hint")!;
  const errorBox = box.querySelector<HTMLElement>("#pay-error")!;
  const saved = loadChoice();
  if (saved.interval) plan.set([saved.interval]);
  method.set([mobileMoney ? "mobile_money" : "card"]);
  const refresh = () => {
    pay.disabled = !plan.value() || !method.value();
    hint.textContent =
      method.value() === "mobile_money"
        ? "M-Pesa pays for the whole month or year up front; we'll remind you before it runs out."
        : method.value() === "card"
          ? "Your card renews automatically. Cancel any time from your alert settings."
          : "";
  };
  plan.onChange(refresh);
  method.onChange(refresh);
  refresh();
  pay.addEventListener("click", async () => {
    errorBox.textContent = "";
    const req: CheckoutRequest = { interval: plan.value()!, method: method.value()! };
    pay.disabled = true;
    pay.textContent = "Opening payment…";
    const res = await api<{ url: string }>("POST", "/api/billing/checkout", req, token);
    if (res.ok && isPaystackURL(res.data.url, "checkout")) {
      clearChoice();
      rememberForReturn(token, paidUntil);
      location.assign(res.data.url);
      return;
    }
    pay.disabled = false;
    pay.textContent = "Continue to payment";
    errorBox.textContent = res.ok ? "Something went wrong. Please try again." : (res.error.error ?? "Something went wrong. Please try again.");
  });
  box.hidden = false;
}

// The settings token rides along to /billing/done in this tab only (sessionStorage: not
// shared with other tabs, gone when the tab closes), so the thank-you page can show when
// the payment lands and lead straight to the settings. The page deletes it on arrival.
const RETURN_KEY = "pay-return";

// paidUntil is the end of any time already paid for, so a payment that adds time can
// be told apart from the time they had before.
function rememberForReturn(token: string, paidUntil: string): void {
  try {
    sessionStorage.setItem(RETURN_KEY, JSON.stringify({ token, before: paidUntil, at: Date.now() }));
  } catch {
    // Blocked storage: the thank-you page then offers the emailed link instead.
  }
}

/** Reads and deletes what was saved before checkout; null if none or over an hour old. */
export function takeReturnToken(): { token: string; before: string } | null {
  try {
    const raw = sessionStorage.getItem(RETURN_KEY);
    sessionStorage.removeItem(RETURN_KEY);
    const v = JSON.parse(raw ?? "null") as { token?: unknown; before?: unknown; at?: unknown } | null;
    if (!v || typeof v.token !== "string" || typeof v.at !== "number" || Date.now() - v.at > 3600_000) return null;
    if (!/^[A-Za-z0-9._~-]{10,512}$/.test(v.token)) return null;
    return { token: v.token, before: typeof v.before === "string" ? v.before : "" };
  } catch {
    return null;
  }
}
