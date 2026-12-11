/**
 * A group of chip buttons. Tapping a chip turns it green (aria-pressed="true"); tapping
 * it again turns it back. Single-choice groups keep exactly one chip on.
 */
export class ChipGroup<V extends string = string> {
  readonly el: HTMLElement;
  private readonly multi: boolean;
  private listeners: Array<(values: V[]) => void> = [];

  constructor(el: HTMLElement) {
    this.el = el;
    this.multi = el.hasAttribute("data-multi");
    el.addEventListener("click", (e) => {
      const chip = (e.target as HTMLElement).closest<HTMLButtonElement>("button.chip");
      if (!chip || !el.contains(chip) || chip.disabled) return;
      this.toggle(chip);
    });
  }

  /** Finds the group by its data-chips name inside root. */
  static find<V extends string>(root: ParentNode, name: string): ChipGroup<V> {
    const el = root.querySelector<HTMLElement>(`[data-chips="${name}"]`);
    if (!el) throw new Error(`no chip group ${name}`);
    return new ChipGroup<V>(el);
  }

  private chips(): HTMLButtonElement[] {
    return Array.from(this.el.querySelectorAll<HTMLButtonElement>("button.chip"));
  }

  private toggle(chip: HTMLButtonElement): void {
    const on = chip.getAttribute("aria-pressed") === "true";
    if (this.multi) {
      chip.setAttribute("aria-pressed", String(!on));
    } else {
      if (on) return; // one must stay chosen
      for (const c of this.chips()) c.setAttribute("aria-pressed", String(c === chip));
    }
    const values = this.values();
    for (const fn of this.listeners) fn(values);
  }

  values(): V[] {
    return this.chips()
      .filter((c) => c.getAttribute("aria-pressed") === "true")
      .map((c) => c.dataset.value as V);
  }

  value(): V | undefined {
    return this.values()[0];
  }

  set(values: readonly V[]): void {
    for (const c of this.chips()) c.setAttribute("aria-pressed", String(values.includes(c.dataset.value as V)));
  }

  onChange(fn: (values: V[]) => void): void {
    this.listeners.push(fn);
  }
}
