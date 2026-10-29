// Mock switch. A public variable injected at build time (only NEXT_PUBLIC_-prefixed vars are readable in the browser).
// On Vercel, set NEXT_PUBLIC_MOCK=1 to run the whole site on mocks with no backend.
export const MOCK = process.env.NEXT_PUBLIC_MOCK === "1";
