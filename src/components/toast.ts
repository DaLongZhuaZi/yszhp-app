// Lightweight toast (UI study §2.6). M1 has no reversible action, so
// there is no Undo button here; the toast is a transient notice only.

let container: HTMLElement | null = null;

function ensureContainer(): HTMLElement {
  if (!container) {
    container = document.createElement("div");
    container.className = "toast-container";
    container.setAttribute("aria-live", "polite");
    document.body.appendChild(container);
  }
  return container;
}

export function showToast(message: string, ms = 2600): void {
  const host = ensureContainer();
  const el = document.createElement("div");
  el.className = "toast";
  el.textContent = message;
  host.appendChild(el);
  // Latest toast on top; keep at most 3 visible.
  while (host.children.length > 3) host.firstElementChild?.remove();
  requestAnimationFrame(() => el.classList.add("show"));
  setTimeout(() => {
    el.classList.remove("show");
    setTimeout(() => el.remove(), 200);
  }, ms);
}
