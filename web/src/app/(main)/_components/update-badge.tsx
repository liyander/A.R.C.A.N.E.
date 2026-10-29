"use client";

import * as React from "react";

import Link from "next/link";

import { ArrowUpCircleIcon } from "lucide-react";

import { api } from "@/lib/api";

/**
 * Top-bar "new version" indicator: checked once per full page load; when an update exists it shows
 * next to the version number, and clicking it jumps to the "Version and updates" card in system settings.
 *
 * The backend caches GitHub results for 30 minutes, so checking on every mount is safe.
 * Unauthenticated GitHub API calls are limited to 60/hour/IP; without that cache, a few open tabs
 * would exhaust the quota, and a real update check would then fail.
 *
 * Failures are always silent: the top bar is no place for errors. Users see the reason by clicking "Check for updates" in settings.
 */
export function UpdateBadge() {
  const [latest, setLatest] = React.useState("");

  React.useEffect(() => {
    let alive = true;
    api
      .checkUpdate()
      .then((r) => {
        // has_update already accounts for whether versions are comparable, so dev builds never show this.
        if (alive && r.has_update && r.latest) setLatest(r.latest.replace(/^v(?=\d)/, ""));
      })
      .catch(() => {
        // Silent: neither a lost connection nor GitHub rate limiting should pop an error in the top bar.
      });
    return () => {
      alive = false;
    };
  }, []);

  if (!latest) return null;

  return (
    <Link
      href="/system/settings"
      title={`New version ${latest} available. Click to update`}
      className="inline-flex items-center gap-1.5 rounded-full bg-primary px-2.5 py-1 font-medium text-primary-foreground text-xs transition-opacity hover:opacity-90"
    >
      {/* Pulsing dot: the top bar is busy and plain text is easy to miss; the animation makes it stand out. */}
      <span className="relative flex size-1.5">
        <span className="absolute inline-flex size-full animate-ping rounded-full bg-primary-foreground opacity-75" />
        <span className="relative inline-flex size-1.5 rounded-full bg-primary-foreground" />
      </span>
      <ArrowUpCircleIcon className="size-3.5" />
      <span className="hidden sm:inline">New version {latest}</span>
      <span className="sm:hidden">New</span>
    </Link>
  );
}
