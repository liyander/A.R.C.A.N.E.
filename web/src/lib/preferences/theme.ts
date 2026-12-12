export const THEME_MODE_OPTIONS = [
  { label: "Light", value: "light" },
  { label: "Dark", value: "dark" },
  { label: "System", value: "system" },
] as const;

export const THEME_MODE_VALUES = THEME_MODE_OPTIONS.map((o) => o.value);
export type ThemeMode = (typeof THEME_MODE_VALUES)[number];
export type ResolvedThemeMode = "light" | "dark";

export const THEME_PRESET_OPTIONS = [
  { label: "Operator", value: "default", primary: { light: "#1f5fd1", dark: "#6ca8ff" } },
  { label: "Phosphor", value: "phosphor", primary: { light: "#15803d", dark: "#4ade80" } },
  { label: "Amber", value: "amber", primary: { light: "#9a5300", dark: "#f5b14c" } },
  { label: "Spectre", value: "spectre", primary: { light: "#6d28d9", dark: "#a78bfa" } },
  { label: "Graphite", value: "graphite", primary: { light: "#141414", dark: "#ededed" } },
  { label: "High contrast", value: "contrast", primary: { light: "#0040c1", dark: "#7fb2ff" } },
] as const;

export const THEME_PRESET_VALUES = THEME_PRESET_OPTIONS.map((p) => p.value);

export type ThemePreset = (typeof THEME_PRESET_OPTIONS)[number]["value"];
