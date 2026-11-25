// Fonts are bundled from node_modules (no network at build time).
// IBM Plex gives the console its technical voice: Sans for text, Condensed for
// small labels, Mono for identifiers, numbers and code.
import localFont from "next/font/local";

const plexSans = localFont({
  src: [
    {
      path: "../../../node_modules/@fontsource/ibm-plex-sans/files/ibm-plex-sans-latin-400-normal.woff2",
      weight: "400",
    },
    {
      path: "../../../node_modules/@fontsource/ibm-plex-sans/files/ibm-plex-sans-latin-500-normal.woff2",
      weight: "500",
    },
    {
      path: "../../../node_modules/@fontsource/ibm-plex-sans/files/ibm-plex-sans-latin-600-normal.woff2",
      weight: "600",
    },
  ],
  variable: "--font-plex-sans",
  preload: false,
  display: "swap",
});
const plexCondensed = localFont({
  src: [
    {
      path: "../../../node_modules/@fontsource/ibm-plex-sans-condensed/files/ibm-plex-sans-condensed-latin-500-normal.woff2",
      weight: "500",
    },
    {
      path: "../../../node_modules/@fontsource/ibm-plex-sans-condensed/files/ibm-plex-sans-condensed-latin-600-normal.woff2",
      weight: "600",
    },
  ],
  variable: "--font-plex-condensed",
  preload: false,
  display: "swap",
});
const plexMono = localFont({
  src: [
    {
      path: "../../../node_modules/@fontsource/ibm-plex-mono/files/ibm-plex-mono-latin-400-normal.woff2",
      weight: "400",
    },
    {
      path: "../../../node_modules/@fontsource/ibm-plex-mono/files/ibm-plex-mono-latin-500-normal.woff2",
      weight: "500",
    },
  ],
  variable: "--font-plex-mono",
  preload: false,
  display: "swap",
});
const geist = localFont({
  src: "../../../node_modules/geist/dist/fonts/geist-sans/Geist-Variable.woff2",
  variable: "--font-geist",
});
const geistMono = localFont({
  src: "../../../node_modules/geist/dist/fonts/geist-mono/GeistMono-Variable.woff2",
  variable: "--font-geist-mono",
  preload: false,
  display: "swap",
});

const geistPixelSquare = localFont({
  src: "../../../node_modules/geist/dist/fonts/geist-pixel/GeistPixel-Square.woff2",
  variable: "--font-geist-pixel-square",
  preload: false,
  display: "swap",
});

export const fontRegistry = {
  plexSans: { label: "IBM Plex Sans", font: plexSans },
  geist: { label: "Geist", font: geist },
  plexMono: { label: "IBM Plex Mono", font: plexMono },
  geistMono: { label: "Geist Mono", font: geistMono },
  geistPixelSquare: { label: "Geist Pixel Square", font: geistPixelSquare },
} as const;

export type FontKey = keyof typeof fontRegistry;

// Every family must be loaded so its CSS variable exists, including the label face
// that is not user-selectable.
export const fontVars = [
  ...(Object.values(fontRegistry) as Array<(typeof fontRegistry)[FontKey]>).map((f) => f.font.variable),
  plexCondensed.variable,
].join(" ");

export const fontOptions = (
  Object.entries(fontRegistry) as [FontKey, { label: string; font: { variable: string } }][]
).map(([key, f]) => ({
  key,
  label: f.label,
  variable: f.font.variable,
}));
