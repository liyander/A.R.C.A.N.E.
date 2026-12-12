"use client";

import { Check, Monitor, Moon, Palette, Sun } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { persistPreference } from "@/lib/preferences/preferences-storage";
import { THEME_PRESET_OPTIONS, type ThemeMode, type ThemePreset } from "@/lib/preferences/theme";
import { applyThemePreset } from "@/lib/preferences/theme-utils";
import { cn } from "@/lib/utils";
import { usePreferencesStore } from "@/stores/preferences/preferences-provider";

const MODES: { value: ThemeMode; label: string; icon: typeof Sun }[] = [
  { value: "light", label: "Light", icon: Sun },
  { value: "dark", label: "Dark", icon: Moon },
  { value: "system", label: "System", icon: Monitor },
];

export function ThemeSwitcher() {
  const themeMode = usePreferencesStore((s) => s.themeMode);
  const setThemeMode = usePreferencesStore((s) => s.setThemeMode);
  const themePreset = usePreferencesStore((s) => s.themePreset);
  const setThemePreset = usePreferencesStore((s) => s.setThemePreset);
  const resolved = usePreferencesStore((s) => s.resolvedThemeMode) ?? "dark";

  const pickMode = (mode: ThemeMode) => {
    setThemeMode(mode);
    void persistPreference("theme_mode", mode);
  };
  const pickPreset = (preset: ThemePreset) => {
    applyThemePreset(preset);
    setThemePreset(preset);
    void persistPreference("theme_preset", preset);
  };

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button size="icon" variant="ghost" aria-label="Theme">
          <Palette />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60">
        <DropdownMenuLabel className="text-xs text-muted-foreground">Theme</DropdownMenuLabel>
        {THEME_PRESET_OPTIONS.map((preset) => (
          <DropdownMenuItem
            key={preset.value}
            onSelect={(event) => {
              event.preventDefault();
              pickPreset(preset.value);
            }}
            className="gap-2.5"
          >
            <span
              aria-hidden="true"
              className="size-3.5 shrink-0 rounded-[3px] ring-1 ring-border"
              style={{ background: resolved === "dark" ? preset.primary.dark : preset.primary.light }}
            />
            <span className="flex-1">{preset.label}</span>
            {themePreset === preset.value && <Check aria-label="Selected" className="size-4 text-primary" />}
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator />
        <fieldset className="grid grid-cols-3 gap-1 p-1">
          <legend className="sr-only">Appearance</legend>
          {MODES.map(({ value, label, icon: Icon }) => (
            <button
              key={value}
              type="button"
              aria-pressed={themeMode === value}
              onClick={() => pickMode(value)}
              className={cn(
                "flex h-9 items-center justify-center gap-1.5 rounded-md text-xs font-medium text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring",
                themeMode === value && "bg-secondary text-foreground",
              )}
            >
              <Icon aria-hidden="true" className="size-3.5" />
              {label}
            </button>
          ))}
        </fieldset>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
