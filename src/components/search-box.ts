// Search box (UI study §2.3: magnifier + clear button).
// Input is debounced 120ms (plan §5, same as Flutter search_page.dart:52)
// before the callback fires; Enter searches immediately.

export interface SearchBoxOptions {
  placeholder?: string;
  initialValue?: string;
  debounceMs?: number;
  onSearch: (query: string) => void;
}

export interface SearchBox {
  element: HTMLElement;
  input: HTMLInputElement;
  setValue: (value: string) => void;
  focus: () => void;
}

export function createSearchBox(opts: SearchBoxOptions): SearchBox {
  const debounceMs = opts.debounceMs ?? 120;
  const wrap = document.createElement("div");
  wrap.className = "search-box";

  const icon = document.createElement("span");
  icon.className = "search-box-icon";
  icon.innerHTML =
    '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>';
  wrap.appendChild(icon);

  const input = document.createElement("input");
  input.type = "search";
  input.placeholder = opts.placeholder ?? "搜索文件…";
  input.value = opts.initialValue ?? "";
  input.setAttribute("aria-label", "搜索");
  wrap.appendChild(input);

  const clear = document.createElement("button");
  clear.type = "button";
  clear.className = "search-box-clear";
  clear.textContent = "×";
  clear.setAttribute("aria-label", "清除搜索");
  clear.hidden = input.value === "";
  wrap.appendChild(clear);

  let timer: ReturnType<typeof setTimeout> | undefined;
  const fire = (q: string) => {
    if (timer !== undefined) clearTimeout(timer);
    timer = undefined;
    opts.onSearch(q);
  };
  const schedule = (q: string) => {
    if (timer !== undefined) clearTimeout(timer);
    timer = setTimeout(() => fire(q), debounceMs);
  };

  input.addEventListener("input", () => {
    clear.hidden = input.value === "";
    schedule(input.value.trim());
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      fire(input.value.trim());
    }
    if (e.key === "Escape") {
      input.value = "";
      clear.hidden = true;
      fire("");
    }
  });
  clear.addEventListener("click", () => {
    input.value = "";
    clear.hidden = true;
    input.focus();
    fire("");
  });

  return {
    element: wrap,
    input,
    setValue: (value: string) => {
      input.value = value;
      clear.hidden = value === "";
    },
    focus: () => input.focus(),
  };
}
