"use client";

import { useEffect, useState } from "react";

import { useRouter } from "next/navigation";

import { Button } from "@/components/ui/button";
import { useOperatorStatus } from "@/hooks/use-operator-status";
import { operatorApi } from "@/lib/operator-api";
import { auth } from "@/lib/auth";
import { AuthStatus } from "../_components/auth-status";
import { PasswordField } from "../_components/password-field";

export default function SetupPage() {
  const router = useRouter();
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const { status, retry } = useOperatorStatus();

  useEffect(() => {
    if (status === "signed-in") window.location.replace("/dashboard");
    if (status === "initialized") router.replace("/login");
  }, [router, status]);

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
      const { token } = await operatorApi.initPassword(password);
      auth.setToken(token);
      router.replace("/dashboard");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Setup failed");
    } finally {
      setLoading(false);
    }
  }

  if (status === "unavailable") return <AuthStatus retry={retry} />;
  if (status !== "needs-setup") return <AuthStatus />;

  return (
    <>
      <div className="mb-6 space-y-2">
        <h1 className="page-title">Set up your account</h1>
        <p id="password-requirements" className="text-sm text-muted-foreground">
          Create an operator password with at least eight characters.
        </p>
      </div>
      <form onSubmit={handleSubmit} className="flex flex-col gap-5" aria-busy={loading}>
        <PasswordField
          id="password"
          name="password"
          label="New password"
          aria-describedby="password-requirements"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoComplete="new-password"
          minLength={8}
          required
        />
        <PasswordField
          id="confirm"
          name="confirm"
          label="Confirm password"
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
          autoComplete="new-password"
          required
        />
        {error && (
          <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            {error}
          </p>
        )}
        <Button type="submit" className="h-11 w-full" disabled={loading || !password || !confirm}>
          {loading ? "Saving..." : "Set password and sign in"}
        </Button>
      </form>
    </>
  );
}
