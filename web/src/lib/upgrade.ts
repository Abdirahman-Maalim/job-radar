import { api, isPaystackCheckout } from "./api";
import { ChipGroup } from "./chips";
import { clearChoice, loadChoice } from "./choice";
import type { CheckoutRequest, Interval, PayMethod } from "./types";

/**
 * The plan and payment choice (templates/partials.html "upgrade-choice") inside box.
 * M-Pesa is offered only when mobileMoney is true: the person lives in Kenya, by the
 * country they gave us. The API checks the same before it takes any money.
 */
export function offerUpgrade(box: HTMLElement, token: string, mobileMoney: boolean): void {
  const plan = ChipGroup.find<Interval>(box, "plan");
  const method = ChipGroup.find<PayMethod>(box, "method");
  const mpesa = box.querySelector<HTMLButtonElement>('[data-value="mobile_money"]')!;
  mpesa.hidden = !mobileMoney;
  const pay = box.querySelector<HTMLButtonElement>("#pay")!;
  const hint = box.querySelector<HTMLElement>("#method-hint")!;
  const errorBox = box.querySelector<HTMLElement>("#pay-error")!;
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
