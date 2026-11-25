export const THEME_MODE_OPTIONS = [
  { label: "Light", value: "light" },
  { label: "Dark", value: "dark" },
  { label: "System", value: "system" },
] as const;

export const THEME_MODE_VALUES = THEME_MODE_OPTIONS.map((o) => o.value);
export type ThemeMode = (typeof THEME_MODE_VALUES)[number];
export type ResolvedThemeMode = "light" | "dark";

export const THEME_PRESET_OPTIONS = [
  {
    label: "Arcane",
    value: "default",
    primary: {
      light: "#3744b8",
      dark: "#aab5ff",
    },
  },
  { label: "Evergreen", value: "evergreen", primary: { light: "#176344", dark: "#77dfae" } },
  { label: "Ember", value: "ember", primary: { light: "#a44722", dark: "#ffae79" } },
  { label: "Lagoon", value: "lagoon", primary: { light: "#12658c", dark: "#72c9f6" } },
  { label: "Graphite", value: "graphite", primary: { light: "#3d4856", dark: "#d0d8e2" } },
] as const;

export const THEME_PRESET_VALUES = THEME_PRESET_OPTIONS.map((p) => p.value);

export type ThemePreset = (typeof THEME_PRESET_OPTIONS)[number]["value"];
