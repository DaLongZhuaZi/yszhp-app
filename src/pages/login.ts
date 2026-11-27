// Login page (M2): the source station is shut down, so login is
// unavailable. This page only states that — it never collects
// credentials and never blocks navigation. It is not wired into the
// router yet (src/router.ts is owned by the coordinator); the login
// dialog (src/components/login-dialog.ts) carries the same notice
// until then.
import { navigate } from "../router";

export function renderLoginPage(container: HTMLElement): () => void {
  container.innerHTML = "";
  const el = document.createElement("div");
  el.className = "centered-state placeholder-page";

  const h = document.createElement("h2");
  h.textContent = "登录不可用";
  el.appendChild(h);

  const p = document.createElement("p");
  p.className = "muted";
  p.textContent = "主站已停服，登录不可用";
  el.appendChild(p);

  const sub = document.createElement("p");
  sub.className = "muted";
  sub.textContent = "浏览目录与下载无需登录。";
  el.appendChild(sub);

  const back = document.createElement("button");
  back.type = "button";
  back.className = "btn";
  back.textContent = "返回目录";
  back.addEventListener("click", () => navigate("#/catalog"));
  el.appendChild(back);

  container.appendChild(el);
  return () => undefined;
}
