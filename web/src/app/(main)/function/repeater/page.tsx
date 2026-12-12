"use client";

import * as React from "react";

import { GitCompareIcon, SendIcon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { api, type RepeaterEntry } from "@/lib/api";
import { cn } from "@/lib/utils";

const SAMPLE = `GET /api/me HTTP/1.1
Host: example.com
Accept: application/json
Cookie: session=...

`;

interface Parsed {
  method: string;
  url: string;
  headers: string;
  body: string;
  error?: string;
}

/** Parse a raw HTTP/1.x request (as copied from traffic or a proxy) into method, URL, headers and body. */
function parseRaw(raw: string, scheme: string): Parsed {
  const text = raw.replace(/\r\n/g, "\n");
  const split = text.indexOf("\n\n");
  const head = split >= 0 ? text.slice(0, split) : text;
  const body = split >= 0 ? text.slice(split + 2) : "";
  const lines = head.split("\n").filter((l, i) => i === 0 || l.trim() !== "");
  const first = (lines[0] ?? "").trim();
  const m = /^([A-Za-z]+)\s+(\S+)(?:\s+HTTP\/[\d.]+)?$/.exec(first);
  if (!m) return { method: "GET", url: "", headers: "", body, error: "First line must look like: GET /path HTTP/1.1" };
  const [, method, target] = m;
  const headerLines = lines.slice(1);
  const host = headerLines
    .find((l) => /^host\s*:/i.test(l))
    ?.split(":")
    .slice(1)
    .join(":")
    .trim();
  let url = target;
  if (!/^https?:\/\//i.test(target)) {
    if (!host) return { method, url: "", headers: "", body, error: "Add a Host header or use an absolute URL" };
    url = `${scheme}://${host}${target.startsWith("/") ? "" : "/"}${target}`;
  }
  return { method: method.toUpperCase(), url, headers: headerLines.join("\n"), body };
}

function toRaw(e: RepeaterEntry): string {
  let path = e.url;
  try {
    const u = new URL(e.url);
    path = u.pathname + u.search;
    const hasHost = /^host\s*:/im.test(e.req_headers);
    return `${e.method} ${path} HTTP/1.1\n${hasHost ? "" : `Host: ${u.host}\n`}${e.req_headers.trim()}\n\n${e.req_body}`;
  } catch {
    return `${e.method} ${path} HTTP/1.1\n${e.req_headers.trim()}\n\n${e.req_body}`;
  }
}

type DiffLine = { t: "same" | "add" | "del"; s: string };

/** Line diff via LCS, capped so a huge body can't freeze the tab. */
function diffLines(a: string, b: string): DiffLine[] {
  const A = a.split("\n").slice(0, 1500);
  const B = b.split("\n").slice(0, 1500);
  const n = A.length;
  const m = B.length;
  const dp: Uint16Array[] = Array.from({ length: n + 1 }, () => new Uint16Array(m + 1));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i][j] = A[i] === B[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
    }
  }
  const out: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (A[i] === B[j]) {
      out.push({ t: "same", s: A[i] });
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      out.push({ t: "del", s: A[i++] });
    } else {
      out.push({ t: "add", s: B[j++] });
    }
  }
  while (i < n) out.push({ t: "del", s: A[i++] });
  while (j < m) out.push({ t: "add", s: B[j++] });
  return out;
}

function statusTone(s: number): string {
  if (s >= 500) return "bg-destructive/15 text-destructive";
  if (s >= 400) return "bg-amber-500/15 text-amber-700 dark:text-amber-300";
  if (s >= 300) return "bg-sky-500/15 text-sky-700 dark:text-sky-300";
  if (s >= 200) return "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300";
  return "bg-muted text-muted-foreground";
}

export default function RepeaterPage() {
  const [raw, setRaw] = React.useState(SAMPLE);
  const [scheme, setScheme] = React.useState("https");
  const [viaProxy, setViaProxy] = React.useState(true);
  const [follow, setFollow] = React.useState(false);
  const [sending, setSending] = React.useState(false);
  const [history, setHistory] = React.useState<RepeaterEntry[]>([]);
  const [current, setCurrent] = React.useState<RepeaterEntry | null>(null);
  const [compareTo, setCompareTo] = React.useState<RepeaterEntry | null>(null);
  const uid = React.useId();

  const load = React.useCallback(async () => {
    try {
      setHistory(await api.repeaterHistory());
    } catch (e) {
      toast.error((e as Error).message);
    }
  }, []);

  React.useEffect(() => {
    void load();
    const pre = sessionStorage.getItem("arcane_repeater_request");
    if (pre) {
      setRaw(pre);
      sessionStorage.removeItem("arcane_repeater_request");
      setScheme(sessionStorage.getItem("arcane_repeater_scheme") ?? "https");
      sessionStorage.removeItem("arcane_repeater_scheme");
    }
  }, [load]);

  const parsed = parseRaw(raw, scheme);

  async function send() {
    if (parsed.error) {
      toast.error(parsed.error);
      return;
    }
    setSending(true);
    try {
      const e = await api.repeaterSend({
        method: parsed.method,
        url: parsed.url,
        headers: parsed.headers,
        body: parsed.body,
        via_proxy: viaProxy,
        follow_redirects: follow,
      });
      if (current) setCompareTo(current);
      setCurrent(e);
      void load();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSending(false);
    }
  }

  const diff = React.useMemo(() => {
    if (!current || !compareTo) return null;
    const a = `${compareTo.resp_headers}\n${compareTo.resp_body}`;
    const b = `${current.resp_headers}\n${current.resp_body}`;
    return diffLines(a, b);
  }, [current, compareTo]);
  const changed = diff ? diff.filter((d) => d.t !== "same").length : 0;

  return (
    <div className="flex min-w-0 flex-1 flex-col gap-4">
      <header className="page-header">
        <div>
          <h1 className="page-title">Repeater</h1>
          <p className="page-description">
            Paste a raw request (from Traffic or any proxy), edit it, send it, and compare the response with an earlier
            one. Requests go through the recording proxy by default, so they show up in Traffic too.
          </p>
        </div>
      </header>

      <div className="grid min-w-0 gap-4 xl:grid-cols-2">
        <section aria-label="Request" className="flex min-w-0 flex-col rounded-lg border bg-card">
          <div className="flex flex-wrap items-center gap-3 border-b px-4 py-2.5">
            <h2 className="text-sm font-semibold">Request</h2>
            <select
              aria-label="Scheme"
              value={scheme}
              onChange={(e) => setScheme(e.target.value)}
              className="h-8 rounded-md border bg-background px-2 text-sm"
            >
              <option value="https">https</option>
              <option value="http">http</option>
            </select>
            <div className="flex items-center gap-1.5">
              <Switch id={`${uid}-proxy`} checked={viaProxy} onCheckedChange={setViaProxy} />
              <Label htmlFor={`${uid}-proxy`} className="text-xs font-normal">
                Via proxy
              </Label>
            </div>
            <div className="flex items-center gap-1.5">
              <Switch id={`${uid}-follow`} checked={follow} onCheckedChange={setFollow} />
              <Label htmlFor={`${uid}-follow`} className="text-xs font-normal">
                Follow redirects
              </Label>
            </div>
            <Button className="ml-auto" size="sm" onClick={() => void send()} disabled={sending}>
              <SendIcon aria-hidden="true" />
              {sending ? "Sending…" : "Send"}
            </Button>
          </div>
          <Textarea
            aria-label="Raw HTTP request"
            value={raw}
            onChange={(e) => setRaw(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                void send();
              }
            }}
            spellCheck={false}
            className="min-h-80 flex-1 resize-y rounded-none border-0 font-mono text-xs focus-visible:ring-0"
          />
          <div className="border-t px-4 py-2 text-xs text-muted-foreground">
            {parsed.error ? (
              <span className="text-destructive">{parsed.error}</span>
            ) : (
              <span className="font-mono">
                {parsed.method} {parsed.url}
              </span>
            )}
            <span className="float-right">Ctrl+Enter to send</span>
          </div>
        </section>

        <section aria-label="Response" className="flex min-w-0 flex-col rounded-lg border bg-card">
          <div className="flex flex-wrap items-center gap-3 border-b px-4 py-2.5">
            <h2 className="text-sm font-semibold">Response</h2>
            {current && (
              <>
                {current.error ? (
                  <Badge className="bg-destructive/15 text-destructive">error</Badge>
                ) : (
                  <Badge className={cn("num", statusTone(current.status))}>{current.status}</Badge>
                )}
                <span className="num text-xs text-muted-foreground">
                  {current.duration_ms} ms · {current.resp_body.length.toLocaleString()} bytes
                </span>
              </>
            )}
            {compareTo && current && (
              <span className="ml-auto flex items-center gap-1.5 text-xs text-muted-foreground">
                <GitCompareIcon aria-hidden="true" className="size-3.5" />
                vs #{compareTo.id}: {changed === 0 ? "identical" : `${changed} lines differ`}
                <Button size="sm" variant="ghost" className="h-6 px-2" onClick={() => setCompareTo(null)}>
                  Clear
                </Button>
              </span>
            )}
          </div>
          {!current ? (
            <p className="px-4 py-12 text-center text-sm text-muted-foreground">Send a request to see the response.</p>
          ) : current.error ? (
            <pre className="p-4 font-mono text-xs whitespace-pre-wrap text-destructive">{current.error}</pre>
          ) : diff ? (
            <pre className="max-h-[32rem] min-h-80 overflow-auto p-0 font-mono text-xs">
              {diff.map((d, i) => (
                <div
                  // biome-ignore lint/suspicious/noArrayIndexKey: diff lines have no identity beyond position
                  key={i}
                  className={cn(
                    "px-4 whitespace-pre-wrap",
                    d.t === "add" && "bg-emerald-500/15",
                    d.t === "del" && "bg-destructive/10 text-muted-foreground line-through",
                  )}
                >
                  {d.t === "add" ? "+ " : d.t === "del" ? "− " : "  "}
                  {d.s}
                </div>
              ))}
            </pre>
          ) : (
            <pre className="max-h-[32rem] min-h-80 overflow-auto p-4 font-mono text-xs whitespace-pre-wrap">
              {current.resp_headers}
              {"\n"}
              {current.resp_body}
            </pre>
          )}
        </section>
      </div>

      <section aria-label="History" className="min-w-0 rounded-lg border bg-card">
        <div className="flex items-center gap-2 border-b px-4 py-2.5">
          <h2 className="text-sm font-semibold">History</h2>
          <span className="text-xs text-muted-foreground">
            Click to open · “Compare” diffs it against the open response
          </span>
          {history.length > 0 && (
            <Button
              size="sm"
              variant="ghost"
              className="ml-auto"
              onClick={async () => {
                if (!window.confirm("Clear the repeater history?")) return;
                await api.clearRepeaterHistory().catch((e: Error) => toast.error(e.message));
                setCompareTo(null);
                void load();
              }}
            >
              <Trash2Icon aria-hidden="true" />
              Clear
            </Button>
          )}
        </div>
        {history.length === 0 ? (
          <p className="px-4 py-6 text-sm text-muted-foreground">No requests sent yet.</p>
        ) : (
          <ul className="max-h-80 divide-y overflow-auto">
            {history.map((h) => (
              <li
                key={h.id}
                className={cn("flex items-center gap-3 px-4 py-2 text-sm", current?.id === h.id && "bg-accent")}
              >
                <span className="num w-10 text-xs text-muted-foreground">#{h.id}</span>
                <Badge variant="outline" className="num">
                  {h.method}
                </Badge>
                <button
                  type="button"
                  className="min-w-0 flex-1 truncate text-left font-mono text-xs hover:underline"
                  onClick={() => {
                    setCurrent(h);
                    setCompareTo(null);
                    setRaw(toRaw(h));
                    setScheme(h.url.startsWith("http://") ? "http" : "https");
                  }}
                >
                  {h.url}
                </button>
                {h.error ? (
                  <Badge className="bg-destructive/15 text-destructive">error</Badge>
                ) : (
                  <Badge className={cn("num", statusTone(h.status))}>{h.status}</Badge>
                )}
                <span className="num w-20 text-right text-xs text-muted-foreground">
                  {h.resp_body.length.toLocaleString()} B
                </span>
                <Button
                  size="sm"
                  variant="ghost"
                  className="h-7"
                  disabled={!current || current.id === h.id}
                  onClick={() => setCompareTo(h)}
                >
                  Compare
                </Button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
