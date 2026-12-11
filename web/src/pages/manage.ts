import { api, takeHashToken } from "../lib/api";
import { clearErrors, mainData, showErrors } from "../lib/form";
import { PrefsForm } from "../lib/prefs";
import { MOBILE_MONEY_COUNTRIES, type Preferences } from "../lib/types";
import { offerUpgrade } from "../lib/upgrade";

// The settings page. The token from the emailed link (after #) stays in this script's
// memory only: never in storage, a cookie or the address bar.

function el<T extends HTMLElement = HTMLElement>(id: string): T {
  const e = document.getElementById(id);
  if (!e) throw new Error(`#${id} missing`);
  return e as T;
}

const token = takeHashToken();
void start();

async function start(): Promise<void> {
  if (!token) {
    askForLink("");
    return;
  }
  const res = await api<Preferences>("GET", "/api/preferences", undefined, token);
  if (!res.ok) {
    askForLink(
      res.status === 401
        ? "This link has expired or was already used to delete the account. Enter your email and we'll send a new one."
        : "We couldn't open your settings just now. Enter your email and we'll send you a fresh link.",
    );
    return;
  }
  showSettings(res.data);
}

function askForLink(reason: string): void {
  el("loading").hidden = true;
  el("link-request").hidden = false;
  if (reason) el("link-reason").textContent = reason;
  const form = el<HTMLFormElement>("link-form");
  const send = el<HTMLButtonElement>("link-send");
  const errorBox = el("link-error");
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    clearErrors(form, errorBox);
    const email = String(new FormData(form).get("email") ?? "").trim();
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      showErrors(form, { errors: { email: "Enter the email address you signed up with." } }, errorBox);
      return;
    }
    send.disabled = true;
    const res = await api("POST", "/api/manage/link", { email });
    send.disabled = false;
    if (!res.ok) {
      showErrors(form, res.error, errorBox);
      return;
    }
    form.hidden = true;
    const sent = el("link-sent");
    sent.hidden = false;
    sent.focus();
  });
}

function showSettings(p: Preferences): void {
  el("loading").hidden = true;
  el("settings").hidden = false;
  el("m-email").textContent = p.email;
  showPlan(p);
  showAlertsSwitch(p.status === "active");

  const form = el<HTMLFormElement>("prefs-form");
  const prefs = new PrefsForm(form, p.max_language_pairs);
  prefs.fill(p);
  form.querySelector<HTMLInputElement>('input[name="name"]')!.value = p.name;
  const save = el<HTMLButtonElement>("save");
  const saved = el("saved");
  const errorBox = el("form-error");
  form.addEventListener("input", () => (saved.textContent = ""));
  form.addEventListener("click", () => (saved.textContent = ""));
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    clearErrors(form, errorBox);
    // The email can't be changed here; the API ignores it either way.
    const req = { ...prefs.request(), email: p.email };
    save.disabled = true;
    save.textContent = "Saving…";
    const res = await api("PUT", "/api/preferences", req, token);
    save.disabled = false;
    save.textContent = "Save changes";
    if (!res.ok) {
      showErrors(form, res.status === 401 ? { error: "This link has expired. Ask for a new one from the bottom of any alert email." } : res.error, errorBox);
      return;
    }
    saved.textContent = "Saved. New jobs will follow these settings.";
  });

  setUpDelete();
}

function showPlan(p: Preferences): void {
  if (mainData("billing") !== "on" || !document.getElementById("plan-box")) return;
  const text = el("plan-text");
  const until = p.paid_until ? new Date(p.paid_until).toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric" }) : "";
  const freePairs = Number(mainData("freePairs")) || 2;
  const paidPairs = Number(mainData("paidPairs")) || 6;
  const renewing = p.plan === "paid" && !p.upgrade_available;
  if (p.plan === "free") {
    text.textContent = `Free: up to ${freePairs} language pairs, with new jobs after a short delay.`;
  } else if (renewing) {
    text.textContent = `Paid, instant alerts and up to ${paidPairs} language pairs. Your card renews on ${until}.`;
  } else {
    text.textContent = `Paid, instant alerts and up to ${paidPairs} language pairs, until ${until}.`;
  }
  if (renewing) {
    el("card-sub").hidden = false;
    const btn = el<HTMLButtonElement>("manage-card");
    btn.addEventListener("click", async () => {
      el("card-error").textContent = "";
      btn.disabled = true;
      const res = await api<{ url: string }>("POST", "/api/billing/manage", undefined, token);
      btn.disabled = false;
      if (res.ok && isPaystackPage(res.data.url)) {
        location.assign(res.data.url);
        return;
      }
      el("card-error").textContent = res.ok ? "Something went wrong. Please try again." : (res.error.error ?? "Something went wrong. Please try again.");
    });
  } else if (p.upgrade_available) {
    // Free: go instant. Paid with M-Pesa (prepaid): add more time before it runs out.
    if (p.plan === "paid") el("upgrade-title").textContent = "Add more time";
    offerUpgrade(el("upgrade"), token, MOBILE_MONEY_COUNTRIES.includes(p.country));
  }
}

/** Paystack's own pages are the only place this page sends anyone for their card. */
function isPaystackPage(url: string): boolean {
  try {
    const u = new URL(url);
    return u.protocol === "https:" && (u.hostname === "paystack.com" || u.hostname.endsWith(".paystack.com"));
  } catch {
    return false;
  }
}

function showAlertsSwitch(active: boolean): void {
  const off = el("alerts-off");
  const stop = el<HTMLButtonElement>("alerts-stop");
  const on = el<HTMLButtonElement>("alerts-on");
  const render = (isActive: boolean) => {
    off.hidden = isActive;
    stop.hidden = !isActive;
    el("stop-text").textContent = isActive
      ? "Stop all job emails. You can turn them back on from this page within 30 days."
      : "Your alerts are off. Turn them back on at the top of this page.";
  };
  const flip = async (want: boolean, btn: HTMLButtonElement) => {
    btn.disabled = true;
    const res = await api("PUT", "/api/alerts", { on: want }, token);
    btn.disabled = false;
    if (res.ok) render(want);
    else el("delete-error").textContent = res.error.error ?? "Something went wrong. Please try again.";
  };
  stop.addEventListener("click", () => void flip(false, stop));
  on.addEventListener("click", () => void flip(true, on));
  render(active);
}

function setUpDelete(): void {
  const del = el<HTMLButtonElement>("delete");
  const confirmBox = el("delete-confirm");
  const errorBox = el("delete-error");
  del.addEventListener("click", () => {
    del.hidden = true;
    confirmBox.hidden = false;
    el("delete-no").focus();
  });
  el("delete-no").addEventListener("click", () => {
    confirmBox.hidden = true;
    del.hidden = false;
    del.focus();
  });
  const yes = el<HTMLButtonElement>("delete-yes");
  yes.addEventListener("click", async () => {
    errorBox.textContent = "";
    yes.disabled = true;
    const res = await api("DELETE", "/api/account", undefined, token);
    yes.disabled = false;
    if (!res.ok) {
      // 409: a card subscription would keep charging; it must be cancelled first.
      errorBox.textContent = res.error.error ?? "Something went wrong. Please try again.";
      confirmBox.hidden = true;
      del.hidden = false;
      return;
    }
    for (const card of Array.from(document.querySelectorAll<HTMLElement>("#settings > .card"))) card.hidden = card.id !== "deleted";
    const done = el("deleted");
    done.hidden = false;
    done.focus();
    window.scrollTo({ top: 0 });
  });
}
