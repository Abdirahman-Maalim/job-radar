import type { ApiErrors } from "./types";

/** Puts each API field error under its field, and anything else in the form-level box. */
export function showErrors(root: ParentNode, err: ApiErrors, formBox: HTMLElement): void {
  clearErrors(root, formBox);
  const fields = err.errors ?? {};
  let first: HTMLElement | null = null;
  for (const [field, msg] of Object.entries(fields)) {
    const box = root.querySelector<HTMLElement>(`[data-error="${CSS.escape(field)}"]`);
    if (box) {
      box.textContent = sentence(msg);
      first ??= box;
    } else {
      formBox.textContent = sentence(`${field.replace(/_/g, " ")} ${msg}`);
    }
  }
  if (err.error) formBox.textContent = sentence(err.error);
  if (!err.errors && !err.error) formBox.textContent = "Something went wrong. Please try again.";
  (first ?? formBox).scrollIntoView({ behavior: "smooth", block: "center" });
}

export function clearErrors(root: ParentNode, formBox: HTMLElement): void {
  root.querySelectorAll<HTMLElement>("[data-error]").forEach((e) => (e.textContent = ""));
  formBox.textContent = "";
}

function sentence(s: string): string {
  const t = s.trim();
  return t ? t[0].toUpperCase() + t.slice(1) + (/[.!?]$/.test(t) ? "" : ".") : t;
}

export function mainData(name: string): string {
  return document.getElementById("main")?.dataset[name] ?? "";
}
