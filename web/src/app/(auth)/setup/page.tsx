"use client";

import { useEffect, useState } from "react";

import { useRouter } from "next/navigation";

import { ArcaneMark, ArcaneWordmark } from "@/components/arcane-logo";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { auth } from "@/lib/auth";

export default function SetupPage() {
  const router = useRouter();
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [checking, setChecking] = useState(true);
  // If the init status can't be fetched, don't assume "not initialized": that would show the setup form
  // on an instance that already has a password, and filling it in would overwrite it. Close the entry instead.
  const [unavailable, setUnavailable] = useState(false);

  useEffect(() => {
    api
      .authStatus()
      .then(({ initialized }) => {
        if (initialized) router.replace("/login");
      })
      .catch((err) => {
        setError(err instanceof Error ? err.message : "Unable to connect to the backend service");
        setUnavailable(true);
      })
      .finally(() => setChecking(false));
  }, [router]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (password !== confirm) {
      setError("Passwords do not match");
      return;
    }
    if (password.length < 8) {
      setError("Password must be at least 8 characters");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const { token } = await api.initPassword(password);
      auth.setToken(token);
      router.replace("/function/tasks");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Setup failed");
    } finally {
      setLoading(false);
    }
  }

  if (checking) return null;

  return (
    <div className="flex h-dvh">
      {/* Left panel */}
      <div className="survey-grid hidden flex-col justify-between border-r bg-sidebar p-10 lg:flex lg:w-[44%]">
        <div className="flex items-center gap-3">
          <ArcaneMark className="size-10" />
          <ArcaneWordmark />
        </div>
        <div className="space-y-2">
          <p className="eyebrow">First run</p>
          <p className="max-w-xs text-muted-foreground text-sm">
            Automatic Reconnaissance &amp; Critical Attack Network Engine. Set the operator password to begin.
          </p>
        </div>
      </div>

      {/* Right panel */}
      <div className="flex w-full items-center justify-center bg-background p-8 lg:w-[56%]">
        <div className="reg-marks w-full max-w-sm space-y-8 p-8">
          <div className="space-y-2">
            <p className="eyebrow">Initial setup</p>
            <h2 className="font-semibold text-2xl tracking-tight">
              {unavailable ? "Unable to verify setup status" : "Set up password"}
            </h2>
            <p className="text-muted-foreground text-sm">
              {unavailable
                ? "The backend or database is temporarily unavailable. To avoid overwriting an existing password on this instance, setup is temporarily disabled. Restore the service and try again."
                : "First time using A.R.C.A.N.E.? Set a sign-in password for your account (at least 8 characters)"}
            </p>
          </div>
          {unavailable ? (
            <div className="flex flex-col gap-4">
              {error && <p className="text-center text-destructive text-sm">{error}</p>}
              <Button type="button" className="w-full" onClick={() => window.location.reload()}>
                Retry
              </Button>
            </div>
          ) : (
            <form onSubmit={handleSubmit} className="flex flex-col gap-4">
              <div className="space-y-1.5">
                <Label htmlFor="password">New password</Label>
                <Input
                  id="password"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="At least 8 characters"
                  autoFocus
                  autoComplete="new-password"
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="confirm">Confirm password</Label>
                <Input
                  id="confirm"
                  type="password"
                  value={confirm}
                  onChange={(e) => setConfirm(e.target.value)}
                  placeholder="Re-enter password"
                  autoComplete="new-password"
                />
              </div>
              {error && <p className="text-destructive text-sm">{error}</p>}
              <Button type="submit" className="w-full" disabled={loading || !password || !confirm}>
                {loading ? "Saving..." : "Set password and sign in"}
              </Button>
            </form>
          )}
        </div>
      </div>
    </div>
  );
}
