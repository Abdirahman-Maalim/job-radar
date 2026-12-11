import { api } from "../lib/api";
import { ChipGroup } from "../lib/chips";
import { loadChoice, saveChoice } from "../lib/choice";
import { COUNTRY_CODES, POPULAR_COUNTRIES } from "../lib/countries";
import { clearErrors, mainData, showErrors } from "../lib/form";
import { LANGUAGES } from "../lib/languages";
import { countryOptions, Picker, type Option } from "../lib/picker";
import type { Frequency, Interval, LanguagePair, PayMethod, ServiceType, SignupRequest, WorkMode, WorkType } from "../lib/types";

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

function setUpSignup(form: HTMLFormElement): void {
  const freePairs = Number(mainData("freePairs")) || 2;
  const services = ChipGroup.find<ServiceType>(form, "service_types");
  const modes = ChipGroup.find<WorkMode>(form, "work_modes");
  const types = ChipGroup.find<WorkType>(form, "work_types");
  const frequency = ChipGroup.find<Frequency>(form, "alert_frequency");
  const planEl = form.querySelector<HTMLElement>('[data-chips="plan"]');
  const plan = planEl ? new ChipGroup<"free" | Interval>(planEl) : undefined;
  const saved = loadChoice();
  if (plan && saved.interval) plan.set([saved.interval]);
  plan?.onChange(([v]) => saveChoice(v === "free" ? {} : { ...loadChoice(), interval: v as Interval }));

  // Language pairs: pick "from" and "into", then add the pair.
  const langOptions: Option[] = LANGUAGES.map(([value, label]) => ({ value, label }));
  const popular = LANGUAGES.slice(0, 8).map(([c]) => c);
  const from = new Picker(el("from-picker"), { options: langOptions, popular, multi: false, placeholder: "Search languages" });
  const into = new Picker(el("to-picker"), { options: langOptions, popular, multi: false, placeholder: "Search languages" });
  const addBtn = el<HTMLButtonElement>("add-pair");
  const pairsEl = el("pairs");
  const names = new Map(LANGUAGES.map(([c, n]) => [c, n]));
  let pairs: LanguagePair[] = [];
  const refreshPairs = () => {
    el("pairs-hint").textContent = `${pairs.length} of ${freePairs}`;
    const same = from.value() !== "" && from.value() === into.value();
    const dup = pairs.some((p) => p.source === from.value() && p.target === into.value());
    addBtn.disabled = !from.value() || !into.value() || same || dup || pairs.length >= freePairs;
    addBtn.textContent = pairs.length >= freePairs ? `${freePairs} pairs on the free plan` : same ? "Pick two different languages" : "Add this pair";
    pairsEl.replaceChildren(
      ...pairs.map((p, i) => {
        const li = document.createElement("li");
        li.className = "pair";
        const label = document.createElement("span");
        label.textContent = `${names.get(p.source) ?? p.source} → ${names.get(p.target) ?? p.target}`;
        const rm = document.createElement("button");
        rm.type = "button";
        rm.className = "pair-remove";
        rm.setAttribute("aria-label", `Remove ${label.textContent}`);
        rm.textContent = "×";
        rm.addEventListener("click", () => {
          pairs = pairs.filter((_, j) => j !== i);
          refreshPairs();
        });
        li.append(label, rm);
        return li;
      }),
    );
  };
  from.onChange(refreshPairs);
  into.onChange(refreshPairs);
  addBtn.addEventListener("click", () => {
    pairs = [...pairs, { source: from.value(), target: into.value() }];
    from.clear();
    into.clear();
    refreshPairs();
  });
  refreshPairs();
  // A pair chosen but not added yet is almost certainly meant to be added.
  const pairsWithPending = (): LanguagePair[] =>
    pairs.length === 0 && from.value() && into.value() && from.value() !== into.value()
      ? [{ source: from.value(), target: into.value() }]
      : pairs;

  const countries = countryOptions(COUNTRY_CODES);
  const country = new Picker(el("country-picker"), { options: countries, popular: POPULAR_COUNTRIES.slice(0, 8), multi: false, placeholder: "Search countries" });
  const workCountries = new Picker(el("work-countries-picker"), {
    options: countries,
    popular: ["US", "GB", "CA", "AE", "DE", "AU"],
    multi: true,
    max: 50,
    placeholder: "Search countries",
  });
  const cityField = el("city-field");
  modes.onChange((v) => (cityField.hidden = !(v.includes("onsite") || v.includes("hybrid"))));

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

  // What each step needs before Continue; the API still checks everything on submit.
  const missing = (i: number): [field: string, msg: string] | null => {
    if (i === 0 && services.values().length === 0) return ["service_types", "Pick at least one kind of work."];
    if (i === 1 && pairsWithPending().length === 0) return ["language_pairs", "Pick the languages you work from and into."];
    if (i === 2 && !country.value()) return ["country", "Pick the country you live in."];
    if (i === 2 && modes.values().length === 0) return ["work_modes", "Pick how you work."];
    if (i === 2 && types.values().length === 0) return ["work_types", "Pick the kind of work you want."];
    return null;
  };
  const errorBox = el("form-error");
  next.addEventListener("click", () => {
    clearErrors(form, errorBox);
    const m = missing(current);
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
    const data = new FormData(form);
    const req: SignupRequest = {
      name: String(data.get("name") ?? "").trim(),
      email: String(data.get("email") ?? "").trim(),
      service_types: services.values(),
      language_pairs: pairsWithPending(),
      work_types: types.values(),
      work_modes: modes.values(),
      country: country.value(),
      city: cityField.hidden ? "" : String(data.get("city") ?? "").trim(),
      work_countries: workCountries.values(),
      alert_frequency: frequency.value() ?? "instant",
      consent: data.get("consent") === "on",
    };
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
