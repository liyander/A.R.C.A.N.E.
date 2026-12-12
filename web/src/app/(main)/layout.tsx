"use client";

import type { ReactNode } from "react";
import * as React from "react";

import { auth } from "@/lib/auth";

import { MainContent } from "./_components/main-content";
import { Workbench } from "./_components/workbench";

export default function Layout({ children }: Readonly<{ children: ReactNode }>) {
  // Client-side auth gate — replaces the Next proxy/middleware that static export
  // disables. No token → bounce to /login; render nothing until confirmed so no
  // protected UI (or its API calls) flashes for a logged-out visitor.
  const [authed, setAuthed] = React.useState(false);
  React.useEffect(() => {
    if (auth.getToken()) {
      setAuthed(true);
    } else {
      // When the client guard decides we are signed out, the cookie must be cleared too: otherwise proxy.ts,
      // seeing only that "a cookie exists", redirects us from /login back to the app, bouncing against this
      // guard in an infinite redirect loop and a blank screen (happens when cookie and localStorage disagree).
      auth.clearToken();
      window.location.href = "/login";
    }
  }, []);

  if (!authed) {
    return (
      <div role="status" className="grid min-h-dvh place-items-center text-sm text-muted-foreground">
        Opening workspace…
      </div>
    );
  }

  return (
    <>
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-primary focus:px-4 focus:py-2 focus:text-primary-foreground"
      >
        Skip to content
      </a>
      <Workbench>
        <MainContent>{children}</MainContent>
      </Workbench>
    </>
  );
}
