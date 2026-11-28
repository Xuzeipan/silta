import { sampleLabel } from "./fixtures.ts";
import { createInitialState, reducer } from "./reducer.ts";
import type { Action, Appearance, SampleId } from "./types.ts";

const app = document.querySelector<HTMLElement>("#app");
if (!app) throw new Error("missing #app");

const modeText = { local: "本地", online: "在线" } as const;

let state = createInitialState(preferredAppearance());

function preferredAppearance(): Appearance {
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function dispatch(action: Action): void {
  state = reducer(state, action);
  paint();
}

function paint(): void {
  document.documentElement.dataset.appearance = state.appearance;

  const status = must("#silta-status");
  status.setAttribute("aria-expanded", String(state.menuOpen));
  const statusMode = must("#status-mode");
  statusMode.textContent = modeText[state.mode];
  statusMode.dataset.mode = state.mode;
  status.dataset.mode = state.mode;

  paintClipboard();

  const menu = must("#status-menu");
  menu.hidden = !state.menuOpen;
  setChecked("#mode-local", state.mode === "local");
  setChecked("#mode-online", state.mode === "online");
  setChecked("#appearance-light", state.appearance === "light");
  setChecked("#appearance-dark", state.appearance === "dark");

  for (const id of ["term", "logline", "paragraph", "concealed"] as const) {
    const node = document.querySelector<HTMLElement>(`[data-sample="${id}"]`);
    if (!node) continue;
    const on = state.sampleId === id;
    node.classList.toggle("is-selected", on);
    node.dataset.selected = on ? "true" : "false";
  }

  const caret = must("#caret");
  const selected = document.querySelector<HTMLElement>("[data-selected='true']");
  if (selected) selected.append(caret);

  must("#target-readout").textContent = `目标：${sampleLabel[state.sampleId]}`;

  const settings = must("#settings");
  settings.hidden = !state.settingsOpen;
  setInput("#local-endpoint", state.localEndpoint);
  setInput("#online-base", state.onlineBaseUrl);
  must("#settings-error").textContent = state.settingsError;

  paintFloat();
  must("#dock-note").textContent = state.dockNote;

  const active = document.activeElement;
  const editing =
    active instanceof HTMLInputElement && active.closest("#settings") !== null;
  if (!editing) must<HTMLElement>("#editor").focus();
  placeFloat();
  updateFocusReadout();
}

let seenClipId = "";

function paintClipboard(): void {
  const list = must("#clipboard");
  const caret = document.querySelector("#caret");
  if (caret && list.contains(caret)) must("#editor").append(caret);
  const head = state.clipboard[0];
  const flashId = head && head.title === "原文" && head.id !== seenClipId ? head.id : "";
  if (head) seenClipId = head.id;
  list.replaceChildren(
    ...state.clipboard.map((item) => {
      const chip = document.createElement(item.concealed ? "button" : "div");
      chip.className = "clip";
      if (item.concealed) {
        chip.classList.add("is-concealed");
        chip.dataset.sample = "concealed";
        chip.setAttribute("type", "button");
        chip.setAttribute("title", "点选后按 ⌥⌘T。原型会拒绝翻译隐藏内容。");
      }
      if (item.id === flashId) chip.classList.add("is-fresh");
      const title = document.createElement("span");
      title.className = "clip-title";
      title.textContent = item.concealed ? "已隐藏" : item.title;
      const text = document.createElement("span");
      text.className = "clip-text";
      text.textContent = item.concealed ? "密码管理器  ••••••••" : item.text.replace(/\s+/g, " ");
      chip.append(title, text);
      return chip;
    }),
  );
}

function paintFloat(): void {
  const float = must("#float");
  const open = state.float !== null;
  const wasHidden = float.hidden;
  float.hidden = !open;
  if (!open || !state.float) return;
  if (wasHidden) {
    float.classList.remove("is-in");
    void float.offsetWidth;
    float.classList.add("is-in");
  }
  const model = state.float;
  float.dataset.kind = model.kind;
  float.dataset.mode = model.modeMarker;
  float.dataset.produced = model.producedMode;
  must("#float-title").textContent = model.title;
  const pill = must("#float-mode");
  pill.textContent = modeText[model.modeMarker];
  pill.dataset.mode = model.modeMarker;

  const source = must("#float-source");
  const showSource = model.kind === "brief" || (model.kind === "full" && !model.source.includes("\n"));
  source.hidden = !showSource;
  source.textContent = model.source;
  source.classList.toggle("is-term", model.kind === "brief");

  must("#float-body").textContent = model.body;

  const stale = must("#float-stale");
  const modeChanged =
    model.kind !== "local-error" &&
    model.kind !== "concealed" &&
    model.producedMode !== state.mode;
  const selectionChanged =
    model.sampleId !== null && model.sampleId !== state.sampleId && model.kind !== "local-error";
  if (modeChanged) {
    stale.hidden = false;
    stale.textContent = "模式已切换。这则结果还是切换前的，再按 ⌥⌘T 才会按新模式翻译。";
  } else if (selectionChanged) {
    stale.hidden = false;
    stale.textContent = "选区已更改。再按 ⌥⌘T 翻译当前选区。";
  } else {
    stale.hidden = true;
    stale.textContent = "";
  }
  must("#float-provenance").textContent = model.provenance;
}

function placeFloat(): void {
  const float = must("#float");
  if (float.hidden) return;
  const anchor = document.querySelector<HTMLElement>("[data-selected='true']");
  if (!anchor) return;
  const rect = anchor.getBoundingClientRect();
  const width = float.offsetWidth;
  const height = float.offsetHeight;
  const shelfTop = must("#shelf").getBoundingClientRect().top;
  const margin = 14;
  const bounds = {
    left: 16,
    top: 64,
    right: window.innerWidth - 16,
    bottom: shelfTop - 8,
  };
  const candidates = [
    { left: rect.right + margin, top: rect.top },
    { left: rect.left - width - margin, top: rect.top },
    { left: Math.min(rect.right - width, bounds.right - width), top: rect.top - height - margin },
    { left: rect.left, top: rect.bottom + margin },
  ];
  const fits = (pos: { left: number; top: number }) =>
    pos.left >= bounds.left &&
    pos.top >= bounds.top &&
    pos.left + width <= bounds.right &&
    pos.top + height <= bounds.bottom;
  const covers = (pos: { left: number; top: number }) =>
    pos.left < rect.right &&
    pos.left + width > rect.left &&
    pos.top < rect.bottom &&
    pos.top + height > rect.top;
  const chosen =
    candidates.find((pos) => fits(pos) && !covers(pos)) ??
    candidates.find((pos) => fits(pos)) ?? {
      left: Math.max(bounds.left, bounds.right - width),
      top: Math.max(bounds.top, bounds.bottom - height),
    };
  float.style.left = `${Math.round(chosen.left)}px`;
  float.style.top = `${Math.round(chosen.top)}px`;
}

function setChecked(selector: string, on: boolean): void {
  must(selector).setAttribute("aria-checked", String(on));
}

function setInput(selector: string, value: string): void {
  const input = must<HTMLInputElement>(selector);
  if (input.value !== value) input.value = value;
}

function must<T extends HTMLElement = HTMLElement>(selector: string): T {
  const node = document.querySelector<T>(selector);
  if (!node) throw new Error(`missing ${selector}`);
  return node;
}

function updateFocusReadout(): void {
  const active = document.activeElement;
  let where = "页面";
  if (active instanceof HTMLElement) {
    if (active.id === "editor") where = "编辑器";
    else if (active.closest("#settings")) where = "设置";
    else if (active.id) where = active.id;
  }
  must("#focus-readout").textContent = `焦点：${where}`;
}

function shortcutFromKeyboard(event: KeyboardEvent): boolean {
  return event.code === "KeyT" && event.altKey && event.metaKey && !event.shiftKey && !event.ctrlKey;
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === "Escape") {
    event.preventDefault();
    if (state.settingsOpen || state.menuOpen) dispatch({ type: "close-popovers" });
    else dispatch({ type: "dismiss" });
    return;
  }
  if (shortcutFromKeyboard(event)) {
    event.preventDefault();
    dispatch({ type: "shortcut" });
  }
}

function onClick(event: MouseEvent): void {
  const target = event.target;
  if (!(target instanceof Element)) return;
  if (target.closest("#silta-status")) {
    dispatch({ type: "toggle-menu" });
    return;
  }
  if (target.closest("#mode-local")) {
    dispatch({ type: "set-mode", mode: "local" });
    return;
  }
  if (target.closest("#mode-online")) {
    dispatch({ type: "set-mode", mode: "online" });
    return;
  }
  if (target.closest("#appearance-light")) {
    dispatch({ type: "set-appearance", appearance: "light" });
    return;
  }
  if (target.closest("#appearance-dark")) {
    dispatch({ type: "set-appearance", appearance: "dark" });
    return;
  }
  if (target.closest("#open-settings")) {
    dispatch({ type: "open-settings" });
    return;
  }
  if (target.closest("#close-settings")) {
    dispatch({ type: "close-settings" });
    return;
  }
  if (target.closest("#shortcut")) {
    dispatch({ type: "shortcut" });
    return;
  }
  if (target.closest("#simulate-failure")) {
    dispatch({ type: "simulate-local-failure" });
    return;
  }
  if (target.closest("#dismiss")) {
    dispatch({ type: "dismiss" });
    return;
  }
  const sample = target.closest<HTMLElement>("[data-sample]");
  const sampleId = sample?.dataset.sample;
  if (isSampleId(sampleId)) {
    dispatch({ type: "select", sampleId });
    return;
  }
  if (state.menuOpen && !target.closest("#status-menu")) {
    dispatch({ type: "close-popovers" });
  }
}

function isSampleId(value: string | undefined): value is SampleId {
  return value === "term" || value === "logline" || value === "paragraph" || value === "concealed";
}

function onMouseDown(event: MouseEvent): void {
  const target = event.target;
  if (!(target instanceof Element)) return;
  if (target.closest("[data-allow-focus]")) return;
  event.preventDefault();
  must<HTMLElement>("#editor").focus();
}

function onInput(event: Event): void {
  const target = event.target;
  if (!(target instanceof HTMLInputElement)) return;
  if (target.id === "local-endpoint") {
    dispatch({ type: "edit-local-endpoint", value: target.value });
  } else if (target.id === "online-base") {
    dispatch({ type: "edit-online-base-url", value: target.value });
  }
}

function tickClock(): void {
  const now = new Date();
  const label = new Intl.DateTimeFormat("zh-CN", {
    weekday: "short",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(now);
  must("#clock").textContent = label;
}

app.addEventListener("click", onClick);
app.addEventListener("mousedown", onMouseDown);
app.addEventListener("input", onInput);
document.addEventListener("keydown", onKeydown);
document.addEventListener("focusin", updateFocusReadout);
window.addEventListener("resize", placeFloat);

tickClock();
window.setInterval(tickClock, 30_000);
paint();
