import { matching, type Option } from "./picker";

/**
 * A text box that opens an A to Z list and narrows it as the person types. The markup
 * (label, input, empty ul) is in the page, so nothing jumps while the script loads.
 */
export class Combobox {
  private chosen = "";
  private shown: Option[] = [];
  private active = -1;

  constructor(
    private readonly input: HTMLInputElement,
    private readonly list: HTMLElement,
    private readonly options: readonly Option[],
  ) {
    this.settle();
    input.addEventListener("focus", () => {
      input.select();
      this.open("");
    });
    input.addEventListener("click", () => {
      if (list.hidden) this.open("");
    });
    input.addEventListener("input", () => {
      this.chosen = "";
      this.open(input.value);
    });
    input.addEventListener("blur", () => {
      this.settle();
      this.close();
    });
    input.addEventListener("keydown", (e) => this.key(e));
    list.addEventListener("mousedown", (e) => e.preventDefault()); // keeps the text box focused
    list.addEventListener("click", (e) => {
      const li = (e.target as HTMLElement).closest<HTMLElement>("[data-value]");
      const picked = this.options.find((o) => o.value === li?.dataset.value);
      if (picked) this.choose(picked);
    });
  }

  value(): string {
    this.settle();
    return this.chosen;
  }

  focus(): void {
    this.input.focus();
  }

  /** Typed text counts as a choice if it names a language or leaves only one. */
  private settle(): void {
    const text = this.input.value.trim();
    if (this.chosen || !text) return;
    const found = matching(this.options, text);
    const exact = found.find((o) => o.label.toLowerCase() === text.toLowerCase());
    const picked = exact ?? (found.length === 1 ? found[0] : undefined);
    if (!picked) return;
    this.chosen = picked.value;
    this.input.value = picked.label;
  }

  private choose(o: Option): void {
    this.chosen = o.value;
    this.input.value = o.label;
    this.close();
  }

  private open(text: string): void {
    this.shown = matching(this.options, text);
    this.list.replaceChildren(
      ...this.shown.map((o, i) => {
        const li = document.createElement("li");
        li.id = `${this.list.id}-${i}`;
        li.dataset.value = o.value;
        li.setAttribute("role", "option");
        li.setAttribute("aria-selected", String(o.value === this.chosen));
        li.textContent = o.label;
        return li;
      }),
    );
    if (this.shown.length === 0) {
      const li = document.createElement("li");
      li.className = "hint";
      li.textContent = "No match. Try another spelling.";
      this.list.append(li);
    }
    this.list.hidden = false;
    this.input.setAttribute("aria-expanded", "true");
    this.move(text.trim() && this.shown.length > 0 ? 0 : this.shown.findIndex((o) => o.value === this.chosen));
  }

  private close(): void {
    this.list.hidden = true;
    this.input.setAttribute("aria-expanded", "false");
    this.input.removeAttribute("aria-activedescendant");
  }

  private move(to: number): void {
    this.active = to;
    Array.from(this.list.children).forEach((li, i) => li.classList.toggle("active", i === to));
    const li = this.list.children[to] as HTMLElement | undefined;
    if (to < 0 || !li) {
      this.list.scrollTop = 0;
      this.input.removeAttribute("aria-activedescendant");
      return;
    }
    this.input.setAttribute("aria-activedescendant", li.id);
    // Scrolls the list only, never the page.
    if (li.offsetTop < this.list.scrollTop) this.list.scrollTop = li.offsetTop;
    const bottom = li.offsetTop + li.offsetHeight;
    if (bottom > this.list.scrollTop + this.list.clientHeight) this.list.scrollTop = bottom - this.list.clientHeight;
  }

  private key(e: KeyboardEvent): void {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (this.list.hidden) this.open("");
      else if (this.shown.length > 0) {
        const step = e.key === "ArrowDown" ? 1 : -1;
        this.move(Math.max(0, Math.min(this.shown.length - 1, this.active + step)));
      }
    } else if (e.key === "Enter" && !this.list.hidden && this.shown[this.active]) {
      e.preventDefault(); // picks the language instead of sending the form
      this.choose(this.shown[this.active]);
    } else if (e.key === "Escape") {
      this.close();
    }
  }
}
