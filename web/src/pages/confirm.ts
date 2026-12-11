import { api, takeHashToken } from "../lib/api";
import { mainData } from "../lib/form";
import { MOBILE_MONEY_COUNTRIES, type ConfirmResponse, type Preferences } from "../lib/types";
import { offerUpgrade } from "../lib/upgrade";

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
  if (manage) {
    const p = document.createElement("p");
    const link = document.createElement("a");
    link.href = `/manage#token=${encodeURIComponent(manage)}`;
    link.textContent = "Change your alerts";
    p.append(link, " any time: every alert email has this link too.");
    status.append(p);
  }
  if (mainData("billing") !== "on" || !manage) return;
  // The payment options depend on where they live, which they told us at sign-up.
  const prefs = await api<Preferences>("GET", "/api/preferences", undefined, manage);
  if (!prefs.ok || !prefs.data.upgrade_available) return;
  offerUpgrade(document.getElementById("upgrade")!, manage, MOBILE_MONEY_COUNTRIES.includes(prefs.data.country));
}

function show(el: HTMLElement, title: string, text: string, good = false): void {
  const h = document.createElement("h1");
  h.textContent = title;
  if (good) h.className = "good";
  const p = document.createElement("p");
  p.textContent = text;
  el.replaceChildren(h, p);
}
