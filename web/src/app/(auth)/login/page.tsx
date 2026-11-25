"use client";

import { useEffect, useRef, useState } from "react";

import { useRouter } from "next/navigation";

import { AlertTriangle, ShieldCheck } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogClose, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useOperatorStatus } from "@/hooks/use-operator-status";
import { ApiError } from "@/lib/http";
import { operatorApi } from "@/lib/operator-api";
import { auth } from "@/lib/auth";
import { AuthStatus } from "../_components/auth-status";
import { PasswordField } from "../_components/password-field";

export default function LoginPage() {
  const router = useRouter();
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const { status, retry } = useOperatorStatus();
  const [agreed, setAgreed] = useState(false);
  const [termsOpen, setTermsOpen] = useState(false);
  const [readToEnd, setReadToEnd] = useState(false);
  const termsBodyRef = useRef<HTMLDivElement>(null);

  // "Agree" is enabled only after scrolling to the bottom of the terms (or when they fit without scrolling).
  function handleTermsScroll() {
    const el = termsBodyRef.current;
    if (!el) return;
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 8) setReadToEnd(true);
  }

  useEffect(() => {
    if (!termsOpen) return;
    // Reset on open, and handle content too short to ever trigger a scroll.
    setReadToEnd(false);
    const el = termsBodyRef.current;
    if (el && el.scrollHeight <= el.clientHeight + 8) setReadToEnd(true);
  }, [termsOpen]);

  useEffect(() => {
    if (status === "signed-in") window.location.replace("/dashboard");
    if (status === "needs-setup") router.replace("/setup");
  }, [router, status]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!agreed) {
      setError("Please read and accept the Terms of Use first");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const { token } = await operatorApi.login("ARTEX", password);
      auth.setToken(token);
      window.location.replace("/dashboard");
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) setError("Incorrect password.");
      else if (err instanceof ApiError && err.status === 429) setError("Too many attempts. Try again in a moment.");
      else setError("Sign-in is unavailable. Try again shortly.");
    } finally {
      setLoading(false);
    }
  }

  if (status === "unavailable") return <AuthStatus retry={retry} />;
  if (status !== "initialized") return <AuthStatus />;

  return (
    <>
      <div className="mb-6 space-y-2">
        <h1 className="page-title">Sign in</h1>
        <p className="text-sm text-muted-foreground">Enter your operator password.</p>
      </div>
      <form onSubmit={handleSubmit} className="flex flex-col gap-5" aria-busy={loading}>
        <div className="space-y-2">
          <Label htmlFor="username">Username</Label>
          <Input
            id="username"
            name="username"
            autoComplete="username"
            value="ARTEX"
            readOnly
            className="h-11 bg-muted"
          />
        </div>
        <PasswordField
          id="password"
          name="password"
          label="Password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoComplete="current-password"
          required
        />
        <div className="flex flex-wrap items-center gap-2">
          <Checkbox id="agree-terms" checked={agreed} onCheckedChange={(value) => setAgreed(value === true)} />
          <Label htmlFor="agree-terms" className="font-normal text-muted-foreground">
            I agree to the
          </Label>
          <button
            type="button"
            onClick={() => setTermsOpen(true)}
            className="rounded-sm text-sm font-medium text-primary underline underline-offset-4 focus-visible:outline-2"
          >
            Terms of Use
          </button>
        </div>
        {error && (
          <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            {error}
          </p>
        )}
        <Button type="submit" className="h-11 w-full" disabled={loading || !password || !agreed}>
          {loading ? "Signing in..." : "Sign in"}
        </Button>
      </form>

      <Dialog open={termsOpen} onOpenChange={setTermsOpen}>
        <DialogContent className="gap-0 p-0 sm:max-w-2xl">
          <DialogHeader className="flex-row items-center gap-3 border-b px-6 py-4">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
              <ShieldCheck className="size-5" />
            </div>
            <div className="space-y-0.5">
              <DialogTitle className="text-base">A.R.C.A.N.E. Terms of Use and Disclaimer</DialogTitle>
              <p className="text-muted-foreground text-xs">
                Version v1.0 · Effective 2026-09-18 · Please read all of the following terms before signing in
              </p>
            </div>
          </DialogHeader>

          <div
            ref={termsBodyRef}
            onScroll={handleTermsScroll}
            className="max-h-[60vh] space-y-5 overflow-y-auto px-6 py-5 text-muted-foreground text-sm leading-relaxed"
          >
            <p className="rounded-lg border bg-muted/40 p-3 text-foreground/80">
              These Terms of Use and Disclaimer (the "Terms") are an agreement between you and the authors and
              contributors of the A.R.C.A.N.E. project regarding your use of this software. Before using it, please read
              carefully and make sure you fully understand each term, especially the disclaimers, limitations of
              liability, and prohibitions marked in bold or highlighted.
              <span className="font-medium text-foreground">
                {" "}
                By downloading, installing, accessing, or using this software in any way, you acknowledge that you have
                read, understood, and agree to be bound by all of these Terms.
              </span>
            </p>

            <section className="space-y-1.5">
              <h4 className="flex items-center gap-2 font-medium text-foreground">
                <span className="flex size-5 items-center justify-center rounded-md bg-muted font-semibold text-muted-foreground text-xs">
                  1
                </span>
                Article 1 · Definitions and open-source license
              </h4>
              <p className="pl-7">
                This software (A.R.C.A.N.E.) is an open-source program released under the GNU Affero General Public
                License v3.0 (AGPL-3.0). Under that license you may freely use, copy, modify, and distribute this
                software; however, any derivative work (including an online service offered to third parties over a
                network) must likewise be released under AGPL-3.0, with its complete corresponding source code made
                available to its users. The full AGPL-3.0 terms are set out in the accompanying LICENSE file.
              </p>
            </section>

            <section className="space-y-1.5">
              <h4 className="flex items-center gap-2 font-medium text-foreground">
                <span className="flex size-5 items-center justify-center rounded-md bg-muted font-semibold text-muted-foreground text-xs">
                  2
                </span>
                Article 2 · Permitted use
              </h4>
              <p className="pl-7">
                This software is provided solely for personal learning, code research, study of security technology
                principles, and technical validation in an isolated local environment that you set up yourself. It is
                intended for non-offensive, non-destructive purposes such as learning, academic research, and code
                review. You may not use this software for any purpose other than those expressly permitted in this
                article.
              </p>
            </section>

            <section className="space-y-2">
              <h4 className="flex items-center gap-2 font-medium text-destructive">
                <span className="flex size-5 items-center justify-center rounded-md bg-destructive/10 font-semibold text-destructive text-xs">
                  3
                </span>
                <AlertTriangle className="size-4" />
                Article 3 · Prohibited conduct
              </h4>
              <ul className="ml-7 list-decimal space-y-1.5 rounded-lg border border-destructive/20 bg-destructive/5 p-3 pl-8 text-foreground/80 marker:text-destructive/70">
                <li>
                  Scanning, probing, exploiting, or attacking any website, online service, or networked system owned by
                  others or by third parties is strictly prohibited (whether or not authorized, and whether or not the
                  assets are your own);
                </li>
                <li>
                  Using this software for any real-world penetration test, offensive/defensive engagement, red/blue team
                  exercise, or production environment is strictly prohibited;
                </li>
                <li>
                  Using this software for unauthorized intrusion, data theft, extortion, denial of service (DoS/DDoS),
                  or any destructive or criminal activity is strictly prohibited;
                </li>
                <li>
                  Removing, altering, or circumventing any copyright, license, or safety notice in this software or its
                  output is strictly prohibited;
                </li>
                <li>
                  Any conduct that violates the laws, regulations, or regulatory requirements of your country or region
                  is strictly prohibited.
                </li>
              </ul>
            </section>

            <section className="space-y-1.5">
              <h4 className="flex items-center gap-2 font-medium text-foreground">
                <span className="flex size-5 items-center justify-center rounded-md bg-muted font-semibold text-muted-foreground text-xs">
                  4
                </span>
                Article 4 · Intellectual property
              </h4>
              <p className="pl-7">
                The copyright and related intellectual property rights in this software belong to the project authors
                and contributors, who grant you rights within the scope of AGPL-3.0. Except for the rights expressly
                granted by that license, these Terms grant you no other rights, express or implied.
              </p>
            </section>

            <section className="space-y-1.5">
              <h4 className="flex items-center gap-2 font-medium text-foreground">
                <span className="flex size-5 items-center justify-center rounded-md bg-muted font-semibold text-muted-foreground text-xs">
                  5
                </span>
                Article 5 · Data and privacy
              </h4>
              <p className="pl-7">
                This software is a self-hosted open-source program. The authors operate no centralized service and do
                not collect or upload your usage data. You alone control all data you generate, process, or access while
                using it, and you are responsible for its lawfulness and security; you bear any consequences of improper
                data handling.
              </p>
            </section>

            <section className="space-y-1.5">
              <h4 className="flex items-center gap-2 font-medium text-foreground">
                <span className="flex size-5 items-center justify-center rounded-md bg-muted font-semibold text-muted-foreground text-xs">
                  6
                </span>
                Article 6 · Compliance and legal liability
              </h4>
              <p className="pl-7">
                You must comply with all laws and regulations of your country or region on cybersecurity, data security,
                personal information protection, computer crime, and related matters (in mainland China, including but
                not limited to the Cybersecurity Law, the Data Security Law, the Personal Information Protection Law,
                and related judicial interpretations).
                <span className="font-medium text-foreground">
                  {" "}
                  You alone bear all legal liability and consequences arising from your violation of the above laws and
                  regulations or of these Terms; the authors and contributors of this software bear none.
                </span>
              </p>
            </section>

            <section className="space-y-1.5">
              <h4 className="flex items-center gap-2 font-medium text-foreground">
                <span className="flex size-5 items-center justify-center rounded-md bg-muted font-semibold text-muted-foreground text-xs">
                  7
                </span>
                Article 7 · Disclaimer and limitation of liability
              </h4>
              <p className="pl-7">
                This software is provided "AS IS" and "AS AVAILABLE", without warranty of any kind, express or implied,
                including but not limited to warranties of merchantability, fitness for a particular purpose, accuracy,
                and non-infringement. To the maximum extent permitted by applicable law, the authors and contributors of
                this software are not liable for any direct, indirect, incidental, special, or consequential damages
                arising from the use of, or inability to use, this software (whether or not it was used properly),
                including but not limited to data loss, system damage, business interruption, lost profits, or legal
                disputes.
              </p>
            </section>

            <section className="space-y-1.5">
              <h4 className="flex items-center gap-2 font-medium text-foreground">
                <span className="flex size-5 items-center justify-center rounded-md bg-muted font-semibold text-muted-foreground text-xs">
                  8
                </span>
                Article 8 · Changes and final interpretation
              </h4>
              <p className="pl-7">
                The authors may update these Terms from time to time as required by law or by the needs of the project.
                Updated versions are released with the project and take effect on publication; continuing to use this
                software means you accept the revised Terms. To the extent permitted by law, the project authors reserve
                the right of final interpretation of these Terms. If any provision of these Terms is held invalid, the
                remaining provisions remain in effect.
              </p>
            </section>
          </div>

          <DialogFooter className="mx-0 mb-0 flex-col items-stretch gap-2 rounded-b-xl px-6 sm:flex-row sm:items-center sm:justify-between">
            <p className="text-muted-foreground text-xs">
              {readToEnd ? "You have reviewed all terms" : "Scroll to the bottom of the terms to confirm"}
            </p>
            <DialogClose asChild>
              <Button
                type="button"
                disabled={!readToEnd}
                onClick={() => {
                  setAgreed(true);
                  setError("");
                }}
              >
                I have read and agree to all terms
              </Button>
            </DialogClose>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
