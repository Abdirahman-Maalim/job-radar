import { ChipGroup } from "./chips";
import { COUNTRY_CODES, POPULAR_COUNTRIES } from "./countries";
import { LANGUAGES } from "./languages";
import { countryOptions, languageOptions, Picker } from "./picker";
import type { Frequency, LanguagePair, Preferences, ServiceType, SignupRequest, WorkMode, WorkType } from "./types";

function el<T extends HTMLElement = HTMLElement>(root: ParentNode, id: string): T {
  const e = root.querySelector<T>(`#${id}`);
  if (!e) throw new Error(`#${id} missing`);
  return e;
}

/**
 * The preference fields (templates/partials.html "prefs-fields" plus the frequency
 * chips), shared by the sign-up form and the settings page.
 */
export class PrefsForm {
  readonly services: ChipGroup<ServiceType>;
  readonly modes: ChipGroup<WorkMode>;
  readonly types: ChipGroup<WorkType>;
  readonly frequency: ChipGroup<Frequency>;
  readonly from: Picker;
  readonly into: Picker;
  readonly country: Picker;
  readonly workCountries: Picker;
  private pairs: LanguagePair[] = [];
  private started?: LanguagePair;
  private readonly cityField: HTMLElement;
  private readonly builder: HTMLElement;
  private readonly addBtn: HTMLButtonElement;
  private readonly moreBtn: HTMLButtonElement;
  private adding = false;
  private readonly pairsEl: HTMLElement;
  private readonly names = new Map(LANGUAGES.map(([c, n]) => [c, n]));

  constructor(
    readonly form: HTMLFormElement,
    private maxPairs: number,
  ) {
    this.services = ChipGroup.find(form, "service_types");
    this.modes = ChipGroup.find(form, "work_modes");
    this.types = ChipGroup.find(form, "work_types");
    this.frequency = ChipGroup.find(form, "alert_frequency");

    const langs = languageOptions();
    const popular = LANGUAGES.slice(0, 8).map(([c]) => c);
    this.from = new Picker(el(form, "from-picker"), { options: langs, popular, multi: false, placeholder: "Search languages" });
    this.into = new Picker(el(form, "to-picker"), { options: langs, popular, multi: false, placeholder: "Search languages" });
    this.builder = el(form, "pair-builder");
    this.addBtn = el<HTMLButtonElement>(form, "add-pair");
    this.moreBtn = el<HTMLButtonElement>(form, "more-pairs");
    this.pairsEl = el(form, "pairs");
    this.from.onChange(() => this.renderPairs());
    this.into.onChange(() => this.renderPairs());
    this.addBtn.addEventListener("click", () => {
      this.pairs = [...this.pairs, { source: this.from.value(), target: this.into.value() }];
      this.closeBuilder();
    });
    this.moreBtn.addEventListener("click", () => {
      this.adding = true;
      this.renderPairs();
      this.from.focus();
    });

    const countries = countryOptions(COUNTRY_CODES);
    this.country = new Picker(el(form, "country-picker"), {
      options: countries,
      popular: POPULAR_COUNTRIES.slice(0, 8),
      multi: false,
      placeholder: "Search countries",
    });
    this.workCountries = new Picker(el(form, "work-countries-picker"), {
      options: countries,
      popular: ["US", "GB", "CA", "AE", "DE", "AU"],
      multi: true,
      max: 50,
      placeholder: "Search countries",
    });
    this.cityField = el(form, "city-field");
    this.modes.onChange(() => this.refreshCity());
    this.renderPairs();
  }

  setMaxPairs(n: number): void {
    this.maxPairs = n;
    this.renderPairs();
  }

  private refreshCity(): void {
    const v = this.modes.values();
    this.cityField.hidden = !(v.includes("onsite") || v.includes("hybrid"));
  }

  private closeBuilder(): void {
    this.adding = false;
    this.from.clear();
    this.into.clear();
    this.renderPairs();
  }

  private renderPairs(): void {
    const { from, into, pairs, maxPairs } = this;
    el(this.form, "pairs-hint").textContent = maxPairs === 1 ? "1 on the free plan" : `${pairs.length} of ${maxPairs}`;
    const same = from.value() !== "" && from.value() === into.value();
    const dup = pairs.some((p) => p.source === from.value() && p.target === into.value());
    const full = pairs.length >= maxPairs;
    // With a pair chosen, the search boxes fold away until another pair is wanted.
    const open = pairs.length === 0 || (this.adding && !full);
    this.builder.hidden = !open;
    this.moreBtn.hidden = open || full;
    this.addBtn.disabled = !from.value() || !into.value() || same || dup || full;
    this.addBtn.textContent = same ? "Pick two different languages" : dup ? "Already added" : "Add this pair";
    this.pairsEl.replaceChildren(
      ...pairs.map((p, i) => {
        const li = document.createElement("li");
        li.className = "pair";
        const label = document.createElement("span");
        label.textContent = `${this.names.get(p.source) ?? p.source} → ${this.names.get(p.target) ?? p.target}`;
        const rm = document.createElement("button");
        rm.type = "button";
        rm.className = "pair-remove";
        rm.setAttribute("aria-label", `Remove ${label.textContent}`);
        rm.textContent = "×";
        rm.addEventListener("click", () => {
          this.pairs = this.pairs.filter((_, j) => j !== i);
          this.renderPairs();
        });
        li.append(label, rm);
        return li;
      }),
    );
  }

  /** The pairs, counting one that's chosen but not added yet: it's almost certainly meant. */
  languagePairs(): LanguagePair[] {
    const f = this.from.value();
    const t = this.into.value();
    const dup = this.pairs.some((p) => p.source === f && p.target === t);
    const meant = f && t && f !== t && !dup && this.pairs.length < this.maxPairs;
    return meant ? [...this.pairs, { source: f, target: t }] : [...this.pairs];
  }

  /** The pair picked at the top of the home page. Picking again replaces it. */
  startWith(pair: LanguagePair): void {
    const same = (a: LanguagePair, b: LanguagePair) => a.source === b.source && a.target === b.target;
    const others = this.pairs.filter((p) => !same(p, pair) && !(this.started && same(p, this.started)));
    this.pairs = [pair, ...others].slice(0, this.maxPairs);
    this.started = pair;
    this.closeBuilder();
  }

  /** Puts saved settings into the fields. */
  fill(p: Preferences): void {
    this.services.set(p.service_types);
    this.modes.set(p.work_modes);
    this.types.set(p.work_types);
    this.frequency.set([p.alert_frequency]);
    this.pairs = [...p.language_pairs];
    this.renderPairs();
    this.country.set(p.country ? [p.country] : []);
    this.workCountries.set(p.work_countries ?? []);
    const city = this.form.querySelector<HTMLInputElement>('input[name="city"]');
    if (city) city.value = p.city ?? "";
    this.refreshCity();
  }

  /** A field that's still empty in this step of the phone wizard, if any. */
  missing(step: number): [field: string, msg: string] | null {
    if (step === 0 && this.languagePairs().length === 0) return ["language_pairs", "Pick the languages you work from and into."];
    if (step === 1 && this.services.values().length === 0) return ["service_types", "Pick at least one kind of work."];
    if (step === 2 && !this.country.value()) return ["country", "Pick the country you live in."];
    if (step === 2 && this.modes.values().length === 0) return ["work_modes", "Pick how you work."];
    if (step === 2 && this.types.values().length === 0) return ["work_types", "Pick the kind of work you want."];
    return null;
  }

  request(): SignupRequest {
    const data = new FormData(this.form);
    return {
      name: String(data.get("name") ?? "").trim(),
      email: String(data.get("email") ?? "").trim(),
      service_types: this.services.values(),
      language_pairs: this.languagePairs(),
      work_types: this.types.values(),
      work_modes: this.modes.values(),
      country: this.country.value(),
      city: this.cityField.hidden ? "" : String(data.get("city") ?? "").trim(),
      work_countries: this.workCountries.values(),
      alert_frequency: this.frequency.value() ?? "instant",
      consent: data.get("consent") === "on",
    };
  }
}
