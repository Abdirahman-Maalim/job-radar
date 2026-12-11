import { api } from "../lib/api";
import type { Preferences } from "../lib/types";
import { takeReturnToken } from "../lib/upgrade";

// After Paystack sends the person back. Paystack adds ?reference=… to the address; we
// don't use it (it isn't a secret, so it can't open anyone's settings) and remove it.
if (location.search) history.replaceState(null, "", location.pathname);

const saved = takeReturnToken();
if (saved) void follow(saved);

function show(id: string): void {
  for (const s of ["done-plain", "done-wait", "done-ok", "done-slow"]) {
    const el = document.getElementById(s);
    if (el) el.hidden = s !== id;
  }
}

async function follow(r: { token: string; before: string }): Promise<void> {
  const settings = `/manage#token=${encodeURIComponent(r.token)}`;
  document.getElementById("done-pairs")?.setAttribute("href", settings);
  document.getElementById("done-settings")?.setAttribute("href", settings);
  show("done-wait");
  const before = r.before ? Date.parse(r.before) : 0;
  // Every 3 seconds for a minute: the webhook usually lands in seconds.
  for (let i = 0; i < 20; i++) {
    const res = await api<Preferences>("GET", "/api/preferences", undefined, r.token);
    if (!res.ok && res.status === 401) break; // link expired or account gone
    if (res.ok && res.data.plan === "paid" && res.data.paid_until && Date.parse(res.data.paid_until) > before) {
      const until = new Date(res.data.paid_until).toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric" });
      const el = document.getElementById("done-until");
      if (el) el.textContent = ` · paid until ${until}`;
      show("done-ok");
      return;
    }
    await new Promise((ok) => setTimeout(ok, 3000));
  }
  show("done-slow");
}
