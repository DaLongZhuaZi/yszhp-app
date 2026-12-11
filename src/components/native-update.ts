import { navigate } from "../router";
import { checkForUpdate } from "../services/updater";

export function watchNativeUpdates(): void {
  const gap = 3 * 60 * 60 * 1000;
  let lastCheck = 0;
  let dismissed = "";
  let notice: HTMLElement | undefined;
  const check = async () => {
    if (document.hidden || Date.now() - lastCheck < gap) return;
    lastCheck = Date.now();
    try {
      const info = await checkForUpdate();
      if (!info || dismissed === info.version || notice?.isConnected) return;
      notice = document.createElement("aside");
      notice.className = "native-update-notice surface";
      notice.setAttribute("aria-label", "应用更新");
      const heading = document.createElement("strong");
      heading.textContent = `云上资料库 ${info.version} 可更新`;
      const actions = document.createElement("div");
      const later = document.createElement("button");
      later.type = "button";
      later.className = "option-btn";
      later.textContent = "稍后";
      later.onclick = () => { dismissed = info.version; notice?.remove(); };
      const open = document.createElement("button");
      open.type = "button";
      open.className = "btn";
      open.textContent = "查看更新";
      open.onclick = () => { notice?.remove(); navigate("#/settings?update=1"); };
      actions.append(later, open);
      notice.append(heading, actions);
      document.body.append(notice);
    } catch { /* Startup and guest browsing are independent of the feed. */ }
  };
  window.setTimeout(() => void check(), 2500);
  document.addEventListener("visibilitychange", () => void check());
}
