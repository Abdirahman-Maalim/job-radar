import { api, takeHashToken } from "../lib/api";

// Opened from the email that manage.ts asks for. A button, not automatic: email scanners open links.
const button = document.getElementById("delete") as HTMLButtonElement | null;
if (button) setUp(button);

function setUp(button: HTMLButtonElement): void {
  const token = takeHashToken();
  const status = document.getElementById("delete-status")!;
  const errorBox = document.getElementById("delete-error")!;
  if (!token) {
    errorBox.textContent = "This link is incomplete. Use the link from our email.";
    return;
  }
  button.disabled = false;
  button.addEventListener("click", async () => {
    errorBox.textContent = "";
    button.disabled = true;
    const res = await api("DELETE", "/api/account", undefined, token);
    if (!res.ok) {
      errorBox.textContent =
        res.status === 401
          ? "This link has expired. Ask for a new one from your alert settings."
          : (res.error.error ?? "Something went wrong. Please try again.");
      button.disabled = false;
      return;
    }
    const h = document.createElement("h1");
    h.textContent = "Your account is deleted";
    const p = document.createElement("p");
    p.textContent = "You won't get any more emails from us.";
    status.replaceChildren(h, p);
    button.hidden = true;
  });
}
