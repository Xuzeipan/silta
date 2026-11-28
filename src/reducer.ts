import { buildConcealed, buildLocalError, buildTranslation, channelLabel, sources } from "./fixtures.ts";
import type { Action, Appearance, ClipItem, FloatModel, Mode, SampleId, State } from "./types.ts";

const onlineFailureNote = "仍是在线。没有切换模式，也没有显示在线结果。";

const keyLike =
  /(?:^|\s)(?:sk-|rk-|pk-|ghp_|github_pat_|xox[baprs]-)|api[_-]?key|bearer\s+[a-z0-9]|secret|password/i;
const userinfo = /^[a-z][a-z0-9+.-]*:\/\/[^/\s:@]+:[^/\s@]+@/i;

export function createInitialState(appearance: Appearance): State {
  return {
    mode: "local",
    appearance,
    sampleId: "term",
    float: null,
    clipboard: [
      { id: "clip-concealed", concealed: true, title: "密码管理器", text: "" },
      { id: "clip-command", concealed: false, title: "命令", text: "go test ./cache -run TestGet" },
    ],
    menuOpen: false,
    settingsOpen: false,
    localEndpoint: "",
    onlineBaseUrl: "",
    settingsError: "",
    dockNote: "",
    nextClipId: 1,
  };
}

function copyOriginal(state: State, text: string): Pick<State, "clipboard" | "nextClipId"> {
  const rest = state.clipboard.filter((item) => item.concealed || item.text !== text);
  const item: ClipItem = {
    id: `copy-${state.nextClipId}`,
    concealed: false,
    title: "原文",
    text,
  };
  return { clipboard: [item, ...rest], nextClipId: state.nextClipId + 1 };
}

function acceptAddress(current: string, value: string): { value: string; error: string } {
  if (keyLike.test(value) || userinfo.test(value.trim())) {
    return { value: current, error: "这里只填写地址，不接受密钥。" };
  }
  if (value.length > 200) {
    return { value: current, error: "地址过长。原型不会保存它。" };
  }
  return { value, error: "" };
}

export function reducer(state: State, action: Action): State {
  switch (action.type) {
    case "select":
      return { ...state, sampleId: action.sampleId, menuOpen: false };
    case "shortcut":
      return translate(state);
    case "set-mode": {
      const float = state.float ? relabel(state.float, action.mode) : null;
      return { ...state, mode: action.mode, float, menuOpen: false, dockNote: "" };
    }
    case "toggle-menu":
      return {
        ...state,
        menuOpen: !state.menuOpen,
        settingsOpen: false,
      };
    case "close-popovers":
      return { ...state, menuOpen: false, settingsOpen: false };
    case "open-settings":
      return { ...state, settingsOpen: true, menuOpen: false };
    case "close-settings":
      return { ...state, settingsOpen: false };
    case "set-appearance":
      return { ...state, appearance: action.appearance, menuOpen: false };
    case "edit-local-endpoint": {
      const next = acceptAddress(state.localEndpoint, action.value);
      return { ...state, localEndpoint: next.value, settingsError: next.error };
    }
    case "edit-online-base-url": {
      const next = acceptAddress(state.onlineBaseUrl, action.value);
      return { ...state, onlineBaseUrl: next.value, settingsError: next.error };
    }
    case "simulate-local-failure":
      return failLocal(state);
    case "dismiss":
      return { ...state, float: null, menuOpen: false, settingsOpen: false, dockNote: "" };
    default:
      return state;
  }
}

function relabel(float: FloatModel, mode: Mode): FloatModel {
  if (float.kind === "local-error" && mode !== "local") {
    return {
      kind: "brief",
      modeMarker: mode,
      producedMode: mode,
      title: "在线",
      source: "",
      body: "再按 ⌥⌘T 翻译。这一次会走在线。",
      provenance: channelLabel(mode),
      sampleId: float.sampleId,
    };
  }
  return {
    ...float,
    modeMarker: mode,
    producedMode: mode,
    provenance: float.kind === "concealed" ? "没有读取隐藏内容" : channelLabel(mode),
  };
}

function translate(state: State): State {
  const base = { ...state, menuOpen: false, dockNote: "" };
  if (state.sampleId === "concealed") {
    return { ...base, float: buildConcealed(state.mode) };
  }
  const sampleId = state.sampleId as Exclude<SampleId, "concealed">;
  const copied = copyOriginal(state, sources[sampleId]);
  return {
    ...base,
    ...copied,
    float: buildTranslation(sampleId, state.mode),
  };
}

function failLocal(state: State): State {
  if (state.mode !== "local") {
    return { ...state, dockNote: onlineFailureNote, menuOpen: false };
  }
  return {
    ...state,
    mode: "local",
    menuOpen: false,
    dockNote: "",
    float: buildLocalError(),
  };
}
