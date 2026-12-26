import { LANGUAGES } from "./languages";

export interface Option {
  value: string;
  label: string;
}

export interface PickerConfig {
  options: readonly Option[];
  /** Values shown before anything is typed. */
  popular: readonly string[];
  multi: boolean;
  max?: number;
  placeholder: string;
}

/**
 * A search box with a list of chips under it. Typing narrows the list; tapping a chip
 * selects it (green) and tapping again deselects it. Works with a keyboard too: the
 * chips are buttons, so Tab and Enter/Space do what you'd expect.
 */
export class Picker {
  private readonly input: HTMLInputElement;
  private readonly list: HTMLElement;
  private readonly chosenEl: HTMLElement;
  private chosen: string[] = [];
  private listeners: Array<() => void> = [];
  private readonly byValue: Map<string, Option>;

  constructor(
    private readonly root: HTMLElement,
    private readonly cfg: PickerConfig,
  ) {
    this.byValue = new Map(cfg.options.map((o) => [o.value, o]));
    const id = root.id + "-input";
    const label = root.dataset.label ?? "";
    const optional = root.hasAttribute("data-optional") ? ' <span class="hint">optional</span>' : "";
    root.innerHTML = `
      <label class="field" for="${id}"></label>
      <div class="picker-chosen chips" aria-live="polite"></div>
      <input id="${id}" type="search" autocomplete="off" spellcheck="false">
      <div class="picker-list chips" role="group"></div>`;
    const lab = root.querySelector("label")!;
    lab.textContent = label; // text, never HTML
    if (optional) lab.insertAdjacentHTML("beforeend", optional);
    this.input = root.querySelector("input")!;
    this.input.placeholder = cfg.placeholder;
    this.list = root.querySelector(".picker-list")!;
    this.chosenEl = root.querySelector(".picker-chosen")!;
    this.list.setAttribute("aria-label", label);
    this.input.addEventListener("input", () => this.render());
    this.input.addEventListener("keydown", (e) => {
      if (e.key !== "Enter") return;
      e.preventDefault(); // Enter picks the first match instead of submitting the form
      const first = this.list.querySelector<HTMLButtonElement>("button.chip");
      first?.click();
    });
    const onClick = (e: Event) => {
      const chip = (e.target as HTMLElement).closest<HTMLButtonElement>("button.chip");
      if (chip?.dataset.value) this.toggle(chip.dataset.value);
    };
    this.list.addEventListener("click", onClick);
    this.chosenEl.addEventListener("click", onClick);
    this.render();
  }

  private toggle(value: string): void {
    if (this.chosen.includes(value)) {
      this.chosen = this.chosen.filter((v) => v !== value);
    } else if (this.cfg.multi) {
      if (this.cfg.max !== undefined && this.chosen.length >= this.cfg.max) return;
      this.chosen = [...this.chosen, value];
    } else {
      this.chosen = [value];
      this.input.value = "";
    }
    this.render();
    for (const fn of this.listeners) fn();
  }

  private chip(o: Option, on: boolean): HTMLButtonElement {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "chip";
    b.dataset.value = o.value;
    b.setAttribute("aria-pressed", String(on));
    b.textContent = o.label;
    return b;
  }

  private render(): void {
    const q = this.input.value.trim().toLowerCase();
    let shown: Option[];
    if (q) {
      shown = matching(this.cfg.options, q);
    } else {
      shown = this.cfg.popular.map((v) => this.byValue.get(v)).filter((o): o is Option => o !== undefined);
    }
    shown = shown.filter((o) => !this.chosen.includes(o.value)).slice(0, q ? 12 : 8);
    // A single choice that's made folds the list away until the person types again.
    this.list.hidden = !this.cfg.multi && this.chosen.length > 0 && !q;
    this.list.replaceChildren(...shown.map((o) => this.chip(o, false)));
    if (q && shown.length === 0) {
      const p = document.createElement("p");
      p.className = "hint";
      p.textContent = "No match. Try another spelling.";
      this.list.append(p);
    }
    const chosen = this.chosen.map((v) => this.byValue.get(v)).filter((o): o is Option => o !== undefined);
    this.chosenEl.replaceChildren(...chosen.map((o) => this.chip(o, true)));
    this.chosenEl.hidden = chosen.length === 0;
  }

  values(): string[] {
    return [...this.chosen];
  }

  value(): string {
    return this.chosen[0] ?? "";
  }

  /** Chooses exactly these values (unknown ones are ignored), e.g. from saved settings. */
  set(values: readonly string[]): void {
    const known = values.filter((v) => this.byValue.has(v));
    this.chosen = this.cfg.multi ? known.slice(0, this.cfg.max ?? known.length) : known.slice(0, 1);
    this.render();
    for (const fn of this.listeners) fn();
  }

  clear(): void {
    this.chosen = [];
    this.render();
    for (const fn of this.listeners) fn();
  }

  onChange(fn: () => void): void {
    this.listeners.push(fn);
  }

  focus(): void {
    this.input.focus();
  }
}

/** The options that fit the typed text: names that start with it first. No text: all of them. */
export function matching(options: readonly Option[], text: string): Option[] {
  const q = text.trim().toLowerCase();
  const starts = options.filter((o) => o.label.toLowerCase().startsWith(q) || o.value.toLowerCase() === q);
  return [...starts, ...options.filter((o) => !starts.includes(o) && o.label.toLowerCase().includes(q))];
}

/** Every language, A to Z. */
export function languageOptions(): Option[] {
  return LANGUAGES.map(([value, label]) => ({ value, label })).sort((a, b) => a.label.localeCompare(b.label, "en"));
}

/** Option lists built from the static data, with names from the browser. */
export function countryOptions(codes: readonly string[]): Option[] {
  let dn: Intl.DisplayNames | undefined;
  try {
    dn = new Intl.DisplayNames(["en"], { type: "region" });
  } catch {
    dn = undefined;
  }
  return codes
    .map((c) => ({ value: c, label: dn?.of(c) ?? c }))
    .sort((a, b) => a.label.localeCompare(b.label, "en"));
}
