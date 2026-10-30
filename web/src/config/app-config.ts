import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "A.R.C.A.N.E.",
  version: packageJson.version,
  copyright: `© ${currentYear}, A.R.C.A.N.E.`,
  meta: {
    title: "A.R.C.A.N.E. — Automatic Reconnaissance & Critical Attack Network Engine",
    description: "Console for an LLM-driven autonomous penetration testing system",
  },
};
