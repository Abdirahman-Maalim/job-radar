import { api } from "../lib/api";
import { ChipGroup } from "../lib/chips";
import { loadChoice, saveChoice } from "../lib/choice";
import { clearErrors, mainData, showErrors } from "../lib/form";
import { LANGUAGES } from "../lib/languages";
import { PrefsForm } from "../lib/prefs";
import type { Interval, PayMethod } from "../lib/types";

setUpPlans();
const form = document.querySelector<HTMLFormElement>("#signup-form");
if (form) setUpSignup(form);

function el<T extends HTMLElement = HTMLElement>(id: string): T {
  const e = document.getElementById(id);
  if (!e) throw new Error(`#${id} missing`);
  return e as T;
}

/** Monthly/yearly switch on the plans, and "Go instant" with the payment choice. */
function setUpPlans(): void {
  const toggleEl = document.querySelector<HTMLElement>('[data-chips="interval"]');
  if (!toggleEl) return; // billing off
  const interval = new ChipGroup<Interval>(toggleEl);
  const price = el("paid-price");
  const per = el("paid-per");
  const go = el<HTMLButtonElement>("go-instant");
  const choice = el("pay-choice");
  const refresh = () => {
    const yearly = interval.value() === "year";
    price.textContent = (yearly ? price.dataset.year : price.dataset.month) ?? "";
    per.textContent = yearly ? "/year" : "/month";
    choice.querySelectorAll<HTMLElement>("[data-price-label]").forEach((s) => {
      s.textContent = `${yearly ? price.dataset.year : price.dataset.month} for a ${yearly ? "year" : "month"}`;
    });
  };
  interval.onChange(refresh);
  refresh();
  go.addEventListener("click", () => {
    const open = choice.hidden;
    choice.hidden = !open;
    go.setAttribute("aria-expanded", String(open));
  });
  choice.addEventListener("click", (e) => {
    const b = (e.target as HTMLElement).closest<HTMLButtonElement>("button[data-method]");
    if (!b) return;
    const picked: Interval = interval.value() ?? "month";
    saveChoice({ interval: picked, method: b.dataset.method as PayMethod });
    // Carry the plan into the form, then go to it: payment follows the email confirmation.
    document.querySelector<HTMLButtonElement>(`[data-chips="plan"] [data-value="${picked}"]`)?.click();
    el("signup").scrollIntoView({ behavior: "smooth" });
  });
}

/** The two language lists at the top: they fill in the sign-up form and lead to it. */
function setUpStart(prefs: PrefsForm, onStart: () => void): void {
  const from = el<HTMLSelectElement>("start-from");
  const into = el<HTMLSelectElement>("start-into");
  const error = el("start-error");
  const options = () => LANGUAGES.map(([code, name]) => new Option(name, code));
  const chosen = [from.value, into.value]; // the browser may have restored a choice
  from.replaceChildren(...options());
  into.replaceChildren(into.options[0], ...options());
  [from.value, into.value] = chosen;
  el<HTMLFormElement>("start").addEventListener("submit", (e) => {
    e.preventDefault();
    error.textContent = !into.value
      ? "Choose the language you work into."
      : from.value === into.value
        ? "Choose two different languages."
        : "";
    if (error.textContent) {
      into.focus();
      return;
    }
    prefs.startWith({ source: from.value, target: into.value });
    onStart();
  });
}

function setUpSignup(form: HTMLFormElement): void {
  const prefs = new PrefsForm(form, Number(mainData("freePairs")) || 2);
  const planEl = form.querySelector<HTMLElement>('[data-chips="plan"]');
  const plan = planEl ? new ChipGroup<"free" | Interval>(planEl) : undefined;
  const saved = loadChoice();
  if (plan && saved.interval) plan.set([saved.interval]);
  plan?.onChange(([v]) => saveChoice(v === "free" ? {} : { ...loadChoice(), interval: v as Interval }));

  // Steps: on phones one at a time with Continue under the thumb; on wider screens the
  // whole form shows at once (the CSS decides; this keeps track of where we are).
  const steps = Array.from(form.querySelectorAll<HTMLElement>(".step"));
  const bars = Array.from(el("progress").children) as HTMLElement[];
  const back = el<HTMLButtonElement>("back");
  const next = el<HTMLButtonElement>("next");
  const submit = el<HTMLButtonElement>("submit");
  const narrow = window.matchMedia("(max-width: 720px)");
  let current = 0;
  const show = (i: number, focus = true) => {
    current = Math.max(0, Math.min(steps.length - 1, i));
    steps.forEach((s, j) => s.classList.toggle("current", j === current));
    bars.forEach((b, j) => b.classList.toggle("done", j <= current));
    el("step-count").textContent = `Step ${current + 1} of ${steps.length}`;
    const wizard = narrow.matches;
    form.classList.toggle("wizard", wizard);
    back.hidden = !wizard || current === 0;
    next.hidden = !wizard || current === steps.length - 1;
    submit.hidden = wizard && current !== steps.length - 1;
    if (wizard && focus) {
      form.scrollIntoView({ behavior: "smooth", block: "start" });
      steps[current].querySelector<HTMLElement>("h3")?.setAttribute("tabindex", "-1");
      steps[current].querySelector<HTMLElement>("h3")?.focus({ preventScroll: true });
    }
  };
  narrow.addEventListener("change", () => show(current, false));
  show(0, false);
  setUpStart(prefs, () => {
    show(0, false);
    el("signup").scrollIntoView({ behavior: "smooth" });
    el("signup-title").focus({ preventScroll: true });
  });

  const errorBox = el("form-error");
  next.addEventListener("click", () => {
    clearErrors(form, errorBox);
    const m = prefs.missing(current);
    if (m) {
      showErrors(form, { errors: { [m[0]]: m[1] } }, errorBox);
      return;
    }
    show(current + 1);
  });
  back.addEventListener("click", () => show(current - 1));

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    clearErrors(form, errorBox);
    const req = prefs.request();
    submit.disabled = true;
    submit.textContent = "Sending…";
    const res = await api<{ status: string }>("POST", "/api/signup", req);
    submit.disabled = false;
    submit.textContent = "Send me a confirmation email";
    if (!res.ok) {
      // On a phone, go back to the first step with a problem before showing it.
      const fields = Object.keys(res.error.errors ?? {});
      const bad = steps.findIndex((s) => fields.some((f) => s.querySelector(`[data-error="${CSS.escape(f)}"]`)));
      if (narrow.matches && bad >= 0) show(bad, false);
      showErrors(form, res.error, errorBox);
      return;
    }
    const paid = plan?.value() === "month" || plan?.value() === "year";
    if (!paid) saveChoice({});
    form.hidden = true;
    el("done-pay").hidden = !paid;
    const done = el("signup-done");
    done.hidden = false;
    done.focus();
    done.scrollIntoView({ behavior: "smooth", block: "center" });
  });
}
