// Greeter and events are generated from the Go code by `mygo generate`.
import { Greeter, Mirror, events } from "./mygo";

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;

$("#greet").addEventListener("submit", async (e) => {
  e.preventDefault();
  $("#greeting").textContent = await Greeter.greet($<HTMLInputElement>("#name").value);
});

const info = await Greeter.info();
$("#info").textContent = `${info.os}/${info.arch} · ${info.goVersion}`;

$("#smoke").addEventListener("click", async () => {
  $("#smoke-result").textContent = "downloading…";
  const r = await Mirror.downloadSmoke();
  $("#smoke-result").textContent = r.ok
    ? `OK: HTTP ${r.status}, ${r.bytes} bytes (want ${r.want})`
    : `FAIL: ${r.error}, HTTP ${r.status}, ${r.bytes} bytes (want ${r.want})`;
});

events.tick.on((time) => {
  $("#clock").textContent = new Date(time).toLocaleTimeString();
});
