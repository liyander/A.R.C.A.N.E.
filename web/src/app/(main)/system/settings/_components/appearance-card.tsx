"use client";

import * as React from "react";

import { TypeIcon } from "lucide-react";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { type FontKey, fontOptions } from "@/lib/fonts/registry";
import { applyFont } from "@/lib/preferences/layout-utils";
import { persistPreference } from "@/lib/preferences/preferences-storage";
import { cn } from "@/lib/utils";
import { usePreferencesStore } from "@/stores/preferences/preferences-provider";

const TEXT_SIZE_KEY = "arcane_text_size";

const TEXT_SIZES = [
  { value: "compact", label: "Compact", sample: "text-[13px]" },
  { value: "default", label: "Default", sample: "text-[15px]" },
  { value: "large", label: "Large", sample: "text-[17px]" },
  { value: "xlarge", label: "Extra large", sample: "text-[19px]" },
] as const;

type TextSize = (typeof TEXT_SIZES)[number]["value"];

// CSS variable each typeface registers; matches the html[data-font] rules in globals.css.
const FONT_VAR: Record<string, string> = {
  interTight: "--font-inter-tight",
  jetbrainsMono: "--font-jetbrains-mono",
  plexSans: "--font-plex-sans",
  geist: "--font-geist",
  geistMono: "--font-geist-mono",
  plexMono: "--font-plex-mono",
  geistPixelSquare: "--font-geist-pixel-square",
};

function applyTextSize(size: TextSize) {
  const root = document.documentElement;
  if (size === "default") root.removeAttribute("data-text-size");
  else root.setAttribute("data-text-size", size);
  try {
    if (size === "default") window.localStorage.removeItem(TEXT_SIZE_KEY);
    else window.localStorage.setItem(TEXT_SIZE_KEY, size);
  } catch {
    // Storage unavailable: the size still applies for this visit.
  }
}

// AppearanceCard lets the operator pick the interface typeface and text size. Both apply at
// once and are remembered in this browser.
export function AppearanceCard({ className }: { className?: string }) {
  const font = usePreferencesStore((s) => s.font);
  const setFont = usePreferencesStore((s) => s.setFont);
  const [size, setSize] = React.useState<TextSize>("default");

  React.useEffect(() => {
    const v = document.documentElement.getAttribute("data-text-size");
    if (v === "compact" || v === "large" || v === "xlarge") setSize(v);
  }, []);

  function pickFont(key: FontKey) {
    applyFont(key);
    setFont(key);
    void persistPreference("font", key);
  }

  function pickSize(next: TextSize) {
    setSize(next);
    applyTextSize(next);
  }

  return (
    <Card className={className}>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <TypeIcon aria-hidden="true" className="size-4" />
          Appearance
        </CardTitle>
        <CardDescription>
          Typeface and text size for the whole interface. Changes apply immediately and are remembered in this
          browser. Colour themes are under the palette button in the top bar.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-5">
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-2 text-sm font-medium">Typeface</legend>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {fontOptions.map((option) => {
              const active = option.key === font;
              return (
                <button
                  key={option.key}
                  type="button"
                  aria-pressed={active}
                  onClick={() => pickFont(option.key)}
                  className={cn(
                    "flex flex-col items-start gap-1 rounded-md border px-3 py-2.5 text-left transition-colors hover:border-foreground/40 focus-visible:outline-2",
                    active && "border-primary bg-primary/10",
                  )}
                >
                  <span className="text-xs text-muted-foreground">{option.label}</span>
                  <span className="text-base" style={{ fontFamily: FONT_VAR[option.key] ? `var(${FONT_VAR[option.key]})` : undefined }}>
                    Recon 10.0.4.12 — Aa Bb 0123
                  </span>
                </button>
              );
            })}
          </div>
        </fieldset>
        <fieldset>
          <legend className="mb-2 text-sm font-medium">Text size</legend>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
            {TEXT_SIZES.map((option) => {
              const active = option.value === size;
              return (
                <button
                  key={option.value}
                  type="button"
                  aria-pressed={active}
                  onClick={() => pickSize(option.value)}
                  className={cn(
                    "flex flex-col items-center gap-1 rounded-md border px-2 py-2.5 transition-colors hover:border-foreground/40 focus-visible:outline-2",
                    active && "border-primary bg-primary/10",
                  )}
                >
                  <span aria-hidden="true" className={cn("font-semibold leading-none", option.sample)}>
                    Aa
                  </span>
                  <span className="text-xs text-muted-foreground">{option.label}</span>
                </button>
              );
            })}
          </div>
        </fieldset>
      </CardContent>
    </Card>
  );
}
