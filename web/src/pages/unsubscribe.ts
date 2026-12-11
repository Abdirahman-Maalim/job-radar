import { api, takeHashToken } from "../lib/api";

const button = document.getElementById("unsub") as HTMLButtonElement | null;
if (button) setUp(button);

function setUp(button: HTMLButtonElement): void {
  const token = takeHashToken();
  const status = document.getElementById("unsub-status")!;
  const errorBox = document.getElementById("unsub-error")!;
  if (!token) {
    errorBox.textContent = "This link is incomplete. Use the unsubscribe link from one of our emails.";
    return;
  }
  button.disabled = false;
  button.addEventListener("click", async () => {
    button.disabled = true;
    const res = await api<{ status: string }>("POST", `/api/unsubscribe?token=${encodeURIComponent(token)}`);
    if (!res.ok) {
      errorBox.textContent = res.status === 400 ? "This link isn't valid any more." : (res.error.error ?? "Something went wrong. Please try again.");
      button.disabled = false;
      return;
    }
    const h = document.createElement("h1");
    h.textContent = "You're unsubscribed.";
    const p = document.createElement("p");
    p.textContent = "No more job alerts. Changed your mind? Sign up again any time on the home page.";
    status.replaceChildren(h, p);
    button.hidden = true;
  });
}
