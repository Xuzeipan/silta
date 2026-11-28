export type Mode = "local" | "online";
export type SampleId = "term" | "logline" | "paragraph" | "concealed";
export type Appearance = "light" | "dark";
export type FloatKind = "brief" | "full" | "concealed" | "local-error";

export interface ClipItem {
  id: string;
  concealed: boolean;
  title: string;
  text: string;
}

export interface FloatModel {
  kind: FloatKind;
  modeMarker: Mode;
  producedMode: Mode;
  title: string;
  source: string;
  body: string;
  provenance: string;
  sampleId: SampleId | null;
}

export interface State {
  mode: Mode;
  appearance: Appearance;
  sampleId: SampleId;
  float: FloatModel | null;
  clipboard: ClipItem[];
  menuOpen: boolean;
  settingsOpen: boolean;
  localEndpoint: string;
  onlineBaseUrl: string;
  settingsError: string;
  dockNote: string;
  nextClipId: number;
}

export type Action =
  | { type: "select"; sampleId: SampleId }
  | { type: "shortcut" }
  | { type: "set-mode"; mode: Mode }
  | { type: "toggle-menu" }
  | { type: "close-popovers" }
  | { type: "open-settings" }
  | { type: "close-settings" }
  | { type: "set-appearance"; appearance: Appearance }
  | { type: "edit-local-endpoint"; value: string }
  | { type: "edit-online-base-url"; value: string }
  | { type: "simulate-local-failure" }
  | { type: "dismiss" };
