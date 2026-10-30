"use client";

import { useEffect, useRef, useState } from "react";

import { useRouter } from "next/navigation";

import { AlertTriangle, ShieldCheck } from "lucide-react";

import { ArcaneMark, ArcaneWordmark } from "@/components/arcane-logo";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogClose, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { APP_CONFIG } from "@/config/app-config";
import { api } from "@/lib/api";
import { auth } from "@/lib/auth";

export default function LoginPage() {
  const router = useRouter();
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [checking, setChecking] = useState(true);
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
    // Already signed in: go straight to the app (the static export has no middleware to do this redirect).
    const token = auth.getToken();
    if (token) {
      // localStorage may still hold credentials while the cookie is gone. Sync first, then make a fresh
      // request so a server guard or router cache doesn't bounce us back to a login page stuck in "checking".
      auth.setToken(token);
      window.location.replace("/function/tasks");
      return;
    }
    api
      .authStatus()
      .then(({ initialized }) => {
        if (!initialized) router.replace("/setup");
      })
      .catch(() => setError("Unable to connect to the backend service"))
      .finally(() => setChecking(false));
  }, [router]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!agreed) {
      setError("Please read and accept the Terms of Use first");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const { token } = await api.login("ARTEX", password);
      auth.setToken(token);
      window.location.replace("/function/tasks");
    } catch {
      setError("Incorrect username or password");
    } finally {
      setLoading(false);
    }
  }

  if (checking) {
    return (
      <div role="status" className="flex min-h-dvh items-center justify-center text-muted-foreground">
        Checking sign-in status…
      </div>
    );
  }

  return (
    <div className="flex h-dvh">
      {/* Left panel: static network diagram */}
      <div className="survey-grid relative hidden flex-col justify-between overflow-hidden border-r bg-sidebar p-10 lg:flex lg:w-[44%]">
        <div className="flex items-center gap-3">
          <ArcaneMark className="size-10" />
          <ArcaneWordmark />
        </div>
        <svg viewBox="0 0 400 280" fill="none" role="img" className="mx-auto w-full max-w-md text-foreground">
          <title>Attack path diagram</title>
          <g stroke="currentColor" strokeOpacity=".35" strokeWidth="1">
            <path d="M60 220 140 140 220 170 300 80M140 140 150 60 220 170M220 170 330 200M300 80 350 130 330 200" />
          </g>
          <path d="M60 220 140 140 220 170 300 80" className="stroke-primary" strokeWidth="2" />
          <g className="fill-sidebar stroke-foreground" strokeWidth="1.4">
            <rect x="143" y="52" width="14" height="14" transform="translate(-7 -7) translate(7 7)" />
            <rect x="343" y="123" width="14" height="14" />
            <rect x="323" y="193" width="14" height="14" />
            <rect x="213" y="163" width="14" height="14" />
          </g>
          <g className="fill-primary">
            <rect x="53" y="213" width="14" height="14" />
            <rect x="133" y="133" width="14" height="14" />
            <rect x="293" y="73" width="14" height="14" />
          </g>
          <g className="eyebrow" fill="currentColor" fillOpacity=".6" fontSize="9">
            <text x="40" y="248">
              ENTRY
            </text>
            <text x="108" y="124">
              FOOTHOLD
            </text>
            <text x="270" y="62">
              OBJECTIVE
            </text>
          </g>
        </svg>
        <div className="space-y-2">
          <p className="eyebrow">Automatic Reconnaissance</p>
          <p className="eyebrow">&amp; Critical Attack Network Engine</p>
          <p className="num pt-2 text-muted-foreground text-xs">v{APP_CONFIG.version}</p>
        </div>
      </div>

      {/* Right panel */}
      <div className="flex w-full items-center justify-center bg-background p-8 lg:w-[56%]">
        <div className="reg-marks w-full max-w-sm space-y-8 p-8">
          <div className="space-y-2">
            <div className="flex items-center gap-2 lg:hidden">
              <ArcaneMark className="size-8" />
              <ArcaneWordmark />
            </div>
            <p className="eyebrow">Operator access</p>
            <h2 className="font-semibold text-2xl tracking-tight">Sign in</h2>
            <p className="text-muted-foreground text-sm">Enter your password to open the console.</p>
          </div>
          <form onSubmit={handleSubmit} className="flex flex-col gap-4">
            <div className="space-y-1.5">
              <Label htmlFor="username">Username</Label>
              <Input id="username" value="ARTEX" readOnly className="num bg-muted text-muted-foreground" />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="password">Password</Label>
              <Input
                id="password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Enter your password"
                autoFocus
                autoComplete="current-password"
              />
            </div>
            <div className="flex items-start gap-2">
              <Checkbox
                id="agree-terms"
                checked={agreed}
                onCheckedChange={(v) => setAgreed(v === true)}
                className="mt-0.5"
              />
              <Label htmlFor="agree-terms" className="font-normal text-muted-foreground text-sm leading-relaxed">
                I have read and agree to the
                <button
                  type="button"
                  onClick={() => setTermsOpen(true)}
                  className="mx-0.5 font-medium text-primary underline-offset-4 hover:underline"
                >
                  Terms of Use
                </button>
              </Label>
            </div>
            {error && <p className="text-destructive text-sm">{error}</p>}
            <Button type="submit" className="w-full" disabled={loading || !password || !agreed}>
              {loading ? "Signing in..." : "Sign in"}
            </Button>
          </form>
        </div>
      </div>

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
    </div>
  );
}
