import { api, isPaystackCheckout, takeHashToken } from "../lib/api";
import { ChipGroup } from "../lib/chips";
import { clearChoice, loadChoice } from "../lib/choice";
import { mainData } from "../lib/form";
import { MOBILE_MONEY_COUNTRIES, type CheckoutRequest, type ConfirmResponse, type Interval, type PayMethod, type Preferences } from "../lib/types";

const status = document.getElementById("confirm-status");
if (status) void confirm(status);

async function confirm(status: HTMLElement): Promise<void> {
  const token = takeHashToken();
  if (!token) {
    show(status, "This link is incomplete", "Open the link from your email again, or sign up again on the home page.");
    return;
  }
  const res = await api<ConfirmResponse>("POST", "/api/confirm", { token });
  if (!res.ok) {
    show(status, "This link has expired or was already used", "If your alerts are already on, you're all set. Otherwise sign up again on the home page.");
    return;
  }
  show(status, "You're in.", "Your job alerts are on. The first matching jobs are on their way to your inbox.", true);
  const manage = res.data.manage_token;
  if (mainData("billing") !== "on" || !manage) return;
  // The payment options depend on where they live, which they told us at sign-up.
  const prefs = await api<Preferences>("GET", "/api/preferences", undefined, manage);
  if (!prefs.ok || !prefs.data.upgrade_available) return;
  offerUpgrade(manage, MOBILE_MONEY_COUNTRIES.includes(prefs.data.country));
}

function offerUpgrade(token: string, mobileMoney: boolean): void {
  const box = document.getElementById("upgrade")!;
  const plan = ChipGroup.find<Interval>(box, "plan");
  const method = ChipGroup.find<PayMethod>(box, "method");
  const mpesa = box.querySelector<HTMLButtonElement>('[data-value="mobile_money"]')!;
  mpesa.hidden = !mobileMoney;
  const pay = document.getElementById("pay") as HTMLButtonElement;
  const hint = document.getElementById("method-hint")!;
  const errorBox = document.getElementById("pay-error")!;
  const saved = loadChoice();
  if (saved.interval) plan.set([saved.interval]);
  if (saved.method === "mobile_money" && mobileMoney) method.set(["mobile_money"]);
  else if (!mobileMoney || saved.method === "card") method.set(["card"]);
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
    if (res.ok && isPaystackCheckout(res.data.url)) {
      clearChoice();
      location.assign(res.data.url);
      return;
    }
    pay.disabled = false;
    pay.textContent = "Continue to payment";
    errorBox.textContent = res.ok ? "Something went wrong. Please try again." : (res.error.error ?? "Something went wrong. Please try again.");
  });
  box.hidden = false;
}

function show(el: HTMLElement, title: string, text: string, good = false): void {
  const h = document.createElement("h1");
  h.textContent = title;
  if (good) h.className = "good";
  const p = document.createElement("p");
  p.textContent = text;
  el.replaceChildren(h, p);
}
