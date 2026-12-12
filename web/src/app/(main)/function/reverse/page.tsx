"use client";

import * as React from "react";

import {
  AlertTriangleIcon,
  BinaryIcon,
  BotIcon,
  CopyIcon,
  FileArchiveIcon,
  Loader2Icon,
  PackageOpenIcon,
  SearchIcon,
  ShieldCheckIcon,
  ShieldXIcon,
  SmartphoneIcon,
  Trash2Icon,
  UploadIcon,
} from "lucide-react";
import { toast } from "sonner";

import { ReverseAIPanel } from "@/components/reverse-ai-panel";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  api,
  type ReverseDisassembly,
  type ReverseFile,
  type ReverseFunction,
  type ReverseReport,
  type ReverseString,
} from "@/lib/api";
import { getLocalStorageValue, setLocalStorageValue } from "@/lib/local-storage.client";
import { cn } from "@/lib/utils";

const AI_KEY = "arcane.reverse.ai";

const hex = (n: number) => `0x${n.toString(16)}`;

function fmtSize(n: number): string {
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
  if (n >= 1 << 10) return `${(n / (1 << 10)).toFixed(1)} KB`;
  return `${n} B`;
}

function copy(text: string, what = "Copied") {
  void navigator.clipboard.writeText(text).then(() => toast.success(what));
}

const STRING_CATEGORIES = [
  "all",
  "url",
  "ip",
  "secret",
  "email",
  "path",
  "command",
  "crypto",
  "sql",
  "registry",
  "debug",
  "format",
];

const CATEGORY_LABEL: Record<string, string> = { url: "URL", ip: "IP", sql: "SQL" };
const catLabel = (c: string) => CATEGORY_LABEL[c] ?? c.charAt(0).toUpperCase() + c.slice(1);

const CATEGORY_TONE: Record<string, string> = {
  secret: "bg-destructive/15 text-destructive",
  url: "bg-sky-500/15 text-sky-700 dark:text-sky-300",
  ip: "bg-violet-500/15 text-violet-700 dark:text-violet-300",
  command: "bg-orange-500/15 text-orange-700 dark:text-orange-300",
  crypto: "bg-amber-500/15 text-amber-700 dark:text-amber-300",
};

function isGood(v: string): boolean | null {
  const s = v.toLowerCase();
  if (s === "enabled" || s === "full") return true;
  if (s === "disabled" || s === "none" || s === "not found") return false;
  return null;
}

export default function ReversePage() {
  const [files, setFiles] = React.useState<ReverseFile[] | null>(null);
  const [selected, setSelected] = React.useState<string | null>(null);
  const [report, setReport] = React.useState<ReverseReport | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [error, setError] = React.useState("");
  const [tab, setTab] = React.useState("overview");
  const [disasmTarget, setDisasmTarget] = React.useState("entry");
  const [openPath, setOpenPath] = React.useState("");
  const [uploading, setUploading] = React.useState(false);
  const fileInput = React.useRef<HTMLInputElement>(null);
  // AI assistance: on by default, remembered in this browser.
  const [aiOn, setAiOn] = React.useState(true);
  const [ask, setAsk] = React.useState<{ text: string; n: number } | null>(null);
  // What the user is looking at inside the tabs (function on screen, string filter…).
  const viewRef = React.useRef<Record<string, string>>({});

  React.useEffect(() => {
    setAiOn(getLocalStorageValue(AI_KEY) !== "off");
  }, []);

  function toggleAI(on: boolean) {
    setAiOn(on);
    setLocalStorageValue(AI_KEY, on ? "on" : "off");
  }

  const askAI = React.useCallback((text: string) => setAsk((a) => ({ text, n: (a?.n ?? 0) + 1 })), []);
  const setView = React.useCallback((k: string, v: string) => {
    viewRef.current[k] = v;
  }, []);

  const pageContext = React.useCallback(() => {
    if (!report) return "";
    const lines = [
      `Reverse engineering page. Open file: ${report.path} (${[report.format, report.kind, report.arch, report.bits ? `${report.bits}-bit` : "", report.language].filter(Boolean).join(", ")}; ${fmtSize(report.size)}; sha256 ${report.sha256})`,
      `Current tab: ${tab}`,
    ];
    if (report.entry) lines.push(`Entry point: ${hex(report.entry)}`);
    if (report.apk?.package) lines.push(`Android package: ${report.apk.package}`);
    if (tab === "disasm" || tab === "functions") lines.push(`Disassembly target: ${disasmTarget}`);
    for (const [k, v] of Object.entries(viewRef.current)) if (v) lines.push(`${k}: ${v}`);
    const sel = window.getSelection()?.toString().trim();
    if (sel) lines.push(`Selected text:\n${sel.slice(0, 2000)}`);
    return lines.join("\n");
  }, [report, tab, disasmTarget]);

  const loadFiles = React.useCallback(async () => {
    try {
      const r = await api.reverseFiles();
      setFiles(r.files);
    } catch (e) {
      toast.error((e as Error).message);
      setFiles([]);
    }
  }, []);

  React.useEffect(() => {
    void loadFiles();
    const p = new URLSearchParams(window.location.search).get("path");
    if (p) setSelected(p);
  }, [loadFiles]);

  React.useEffect(() => {
    if (!selected) return;
    let alive = true;
    setLoading(true);
    setError("");
    setReport(null);
    setTab("overview");
    setDisasmTarget("entry");
    api
      .reverseAnalyze(selected)
      .then((r) => alive && setReport(r))
      .catch((e: Error) => alive && setError(e.message))
      .finally(() => alive && setLoading(false));
    const url = new URL(window.location.href);
    url.searchParams.set("path", selected);
    window.history.replaceState(null, "", url);
    return () => {
      alive = false;
    };
  }, [selected]);

  async function upload(list: FileList | null) {
    if (!list || list.length === 0) return;
    setUploading(true);
    try {
      let last = "";
      for (const f of Array.from(list)) {
        last = (await api.reverseUpload(f)).path;
      }
      await loadFiles();
      if (last) setSelected(last);
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setUploading(false);
      if (fileInput.current) fileInput.current.value = "";
    }
  }

  async function remove(f: ReverseFile) {
    if (!window.confirm(`Delete ${f.name} from the workspace?`)) return;
    try {
      await api.reverseDelete(f.path);
      if (selected === f.path) {
        setSelected(null);
        setReport(null);
      }
      void loadFiles();
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  const showAI = aiOn && !!report && !loading;

  function disassemble(target: string) {
    setDisasmTarget(target);
    setTab("disasm");
  }

  return (
    <div className="flex min-w-0 flex-1 flex-col gap-4">
      <header className="page-header">
        <div>
          <h1 className="page-title">Reverse engineering</h1>
          <p className="page-description">
            Static analysis of executables, libraries and mobile apps (ELF, PE, Mach-O, APK, JAR, DEX): headers,
            hardening, imports, strings, functions and disassembly for x86, x86-64, ARM and ARM64. Files are never run.
            Agents use the same engine through the <code className="text-xs">re_*</code> tools.
          </p>
        </div>
        <input
          ref={fileInput}
          type="file"
          multiple
          className="hidden"
          onChange={(e) => void upload(e.target.files)}
          aria-label="Upload files to analyze"
        />
        <div className="flex items-center gap-2 rounded-md border px-3 py-1.5">
          <BotIcon aria-hidden="true" className="size-4 text-primary" />
          <Label htmlFor="re-ai" className="text-sm">
            AI assistant
          </Label>
          <Switch id="re-ai" checked={aiOn} onCheckedChange={toggleAI} />
        </div>
        <Button onClick={() => fileInput.current?.click()} disabled={uploading}>
          {uploading ? <Loader2Icon className="animate-spin" aria-hidden="true" /> : <UploadIcon aria-hidden="true" />}
          {uploading ? "Uploading…" : "Upload file"}
        </Button>
      </header>

      <div
        className={cn(
          "grid min-h-0 min-w-0 flex-1 gap-4",
          showAI
            ? "lg:grid-cols-[16rem_minmax(0,1fr)] xl:grid-cols-[15rem_minmax(0,1fr)_26rem] 2xl:grid-cols-[17rem_minmax(0,1fr)_30rem]"
            : "lg:grid-cols-[19rem_minmax(0,1fr)]",
        )}
      >
        <aside
          aria-label="Files"
          className="flex min-w-0 flex-col gap-2"
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            void upload(e.dataTransfer.files);
          }}
        >
          <form
            className="flex gap-1.5"
            onSubmit={(e) => {
              e.preventDefault();
              if (openPath.trim()) setSelected(openPath.trim().replace(/^\/+/, ""));
            }}
          >
            <Input
              value={openPath}
              onChange={(e) => setOpenPath(e.target.value)}
              placeholder="Open a workspace path…"
              aria-label="Workspace path to open"
              className="h-8 text-sm"
            />
            <Button type="submit" size="sm" variant="outline" disabled={!openPath.trim()}>
              Open
            </Button>
          </form>
          {files === null ? (
            <p className="text-muted-foreground text-sm">Loading…</p>
          ) : files.length === 0 ? (
            <div className="rounded-lg border border-dashed px-4 py-10 text-center text-muted-foreground text-sm">
              Drop a binary, library, APK or JAR here, or use Upload. Files are saved to the workspace folder{" "}
              <code>reverse/</code>.
            </div>
          ) : (
            <ul className="flex flex-col gap-1">
              {files.map((f) => (
                <li key={f.path}>
                  <div
                    className={cn(
                      "group flex items-center gap-2 rounded-md border border-transparent px-3 py-2 hover:bg-accent",
                      selected === f.path && "border-border bg-card shadow-[inset_3px_0_0_var(--primary)]",
                    )}
                  >
                    <button type="button" className="min-w-0 flex-1 text-left" onClick={() => setSelected(f.path)}>
                      <span className="block truncate font-medium">{f.name}</span>
                      <span className="mt-0.5 flex gap-2 text-muted-foreground text-xs">
                        <span className="num">{f.format}</span>
                        <span>{fmtSize(f.size)}</span>
                        {f.path.includes("/extracted/") && <span>extracted</span>}
                      </span>
                    </button>
                    <Button
                      size="icon"
                      variant="ghost"
                      className="size-7 opacity-60 group-hover:opacity-100"
                      aria-label={`Delete ${f.name}`}
                      onClick={() => void remove(f)}
                    >
                      <Trash2Icon aria-hidden="true" />
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </aside>

        <section aria-label="Analysis" className="min-w-0 rounded-lg border bg-card">
          {!selected ? (
            <EmptyState />
          ) : loading ? (
            <div className="flex items-center gap-2 p-6 text-muted-foreground text-sm">
              <Loader2Icon className="size-4 animate-spin" aria-hidden="true" /> Analyzing {selected}…
            </div>
          ) : error ? (
            <div className="p-6 text-destructive text-sm">{error}</div>
          ) : report ? (
            <Tabs value={tab} onValueChange={setTab} className="gap-0">
              <div className="border-b px-4 pt-3">
                <div className="mb-2 flex flex-wrap items-center gap-2">
                  <BinaryIcon aria-hidden="true" className="size-4 text-primary" />
                  <h2 className="truncate font-semibold">{report.name}</h2>
                  <Badge variant="secondary">{report.format}</Badge>
                  {report.arch && <Badge variant="outline">{report.arch}</Badge>}
                  {report.language && <Badge variant="outline">{report.language}</Badge>}
                  {aiOn ? (
                    <Button size="sm" variant="outline" className="ml-auto h-7" onClick={() => askAI("/triage")}>
                      <BotIcon aria-hidden="true" />
                      Triage with AI
                    </Button>
                  ) : (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="ml-auto h-7"
                      onClick={() =>
                        copy(
                          `Reverse engineer the file ${report.path} with the re_* tools: start with re_analyze, then look for hardcoded secrets, endpoints, auth or license checks and anything exploitable.`,
                          "Agent prompt copied: paste it in Chat",
                        )
                      }
                    >
                      <CopyIcon aria-hidden="true" />
                      Prompt for an agent
                    </Button>
                  )}
                </div>
                <TabsList variant="line" className="-mb-px">
                  <TabsTrigger value="overview">Overview</TabsTrigger>
                  {report.apk && <TabsTrigger value="android">Android</TabsTrigger>}
                  {report.archive && <TabsTrigger value="archive">Archive</TabsTrigger>}
                  <TabsTrigger value="strings">Strings</TabsTrigger>
                  {report.can_disassemble && <TabsTrigger value="functions">Functions</TabsTrigger>}
                  {report.can_disassemble && <TabsTrigger value="disasm">Disassembly</TabsTrigger>}
                  <TabsTrigger value="hex">Hex</TabsTrigger>
                </TabsList>
              </div>
              <TabsContent value="overview" className="p-4">
                <Overview report={report} onDisasm={disassemble} />
              </TabsContent>
              {report.apk && (
                <TabsContent value="android" className="p-4">
                  <AndroidView
                    report={report}
                    onExtracted={(p) => {
                      void loadFiles();
                      setSelected(p);
                    }}
                  />
                </TabsContent>
              )}
              {report.archive && (
                <TabsContent value="archive" className="p-4">
                  <ArchiveView
                    report={report}
                    onExtracted={(p) => {
                      void loadFiles();
                      setSelected(p);
                    }}
                  />
                </TabsContent>
              )}
              <TabsContent value="strings" className="p-4">
                <StringsView path={report.path} onAsk={aiOn ? askAI : undefined} onView={setView} />
              </TabsContent>
              {report.can_disassemble && (
                <TabsContent value="functions" className="p-4">
                  <FunctionsView path={report.path} onDisasm={disassemble} />
                </TabsContent>
              )}
              {report.can_disassemble && (
                <TabsContent value="disasm" className="p-4">
                  <DisasmView
                    path={report.path}
                    target={disasmTarget}
                    onTarget={setDisasmTarget}
                    onAsk={aiOn ? askAI : undefined}
                    onView={setView}
                  />
                </TabsContent>
              )}
              <TabsContent value="hex" className="p-4">
                <HexView path={report.path} size={report.size} />
              </TabsContent>
            </Tabs>
          ) : null}
        </section>

        {showAI && report && (
          <div className="min-w-0 lg:col-span-2 xl:sticky xl:top-4 xl:col-span-1 xl:h-[calc(100dvh-9rem)] xl:self-start">
            <div className="flex h-[36rem] flex-col xl:h-full">
              <ReverseAIPanel file={{ path: report.path, name: report.name }} context={pageContext} ask={ask} />
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

function EmptyState() {
  return (
    <div className="grid gap-6 p-8 text-muted-foreground text-sm md:grid-cols-3">
      <div>
        <BinaryIcon aria-hidden="true" className="mb-2 size-5 text-primary" />
        <p className="font-medium text-foreground">Native binaries</p>
        <p>
          ELF, PE (EXE/DLL) and Mach-O: hardening flags, imports, exports, Go build info, function list and disassembly.
        </p>
      </div>
      <div>
        <SmartphoneIcon aria-hidden="true" className="mb-2 size-5 text-primary" />
        <p className="font-medium text-foreground">Android apps</p>
        <p>
          Decoded manifest, permissions, exported components and deep links, frameworks, native libraries and DEX
          strings.
        </p>
      </div>
      <div>
        <FileArchiveIcon aria-hidden="true" className="mb-2 size-5 text-primary" />
        <p className="font-medium text-foreground">Java archives</p>
        <p>JAR / WAR contents, main class, packages and config files with embedded secrets.</p>
      </div>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className="truncate text-sm">{children}</dd>
    </div>
  );
}

function Overview({ report: r, onDisasm }: { report: ReverseReport; onDisasm: (t: string) => void }) {
  const [openLib, setOpenLib] = React.useState<string | null>(null);
  const interesting = Object.entries(r.interesting ?? {}).sort((a, b) => {
    const order = ["secret", "url", "ip", "email", "command", "path", "registry", "crypto", "sql", "debug"];
    return order.indexOf(a[0]) - order.indexOf(b[0]);
  });
  return (
    <div className="grid gap-6">
      <dl className="grid grid-cols-2 gap-x-6 gap-y-3 md:grid-cols-4">
        <Field label="Kind">{r.kind || "—"}</Field>
        <Field label="Architecture">
          {r.arch ? `${r.arch}${r.bits ? ` · ${r.bits}-bit` : ""}${r.endian ? ` · ${r.endian}` : ""}` : "—"}
        </Field>
        <Field label="Size">{fmtSize(r.size)}</Field>
        <Field label="Entropy">{r.entropy.toFixed(2)} / 8</Field>
        <Field label="Entry point">
          {r.entry ? (
            <button
              type="button"
              className="num text-primary hover:underline"
              onClick={() => onDisasm("entry")}
              disabled={!r.can_disassemble}
            >
              {hex(r.entry)}
            </button>
          ) : (
            "—"
          )}
        </Field>
        <Field label="Functions">{r.function_count ? r.function_count.toLocaleString() : "—"}</Field>
        <Field label="Symbols">{r.stripped ? "stripped" : "present"}</Field>
        <Field label="Language">{r.language || "—"}</Field>
      </dl>

      <div className="grid gap-1 font-mono text-xs">
        {(["md5", "sha1", "sha256"] as const).map((h) => (
          <button
            key={h}
            type="button"
            className="flex min-w-0 gap-2 text-left hover:text-primary"
            onClick={() => copy(r[h], `${h.toUpperCase()} copied`)}
          >
            <span className="w-14 shrink-0 text-muted-foreground uppercase">{h}</span>
            <span className="truncate">{r[h]}</span>
          </button>
        ))}
      </div>

      {r.packed && (
        <div className="flex items-start gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm">
          <AlertTriangleIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-amber-600" />
          <span>
            Looks packed or encrypted: {r.packed}. Unpack it first (for UPX: <code>upx -d</code>) for meaningful strings
            and code.
          </span>
        </div>
      )}

      {r.notes.length > 0 && (
        <ul className="grid gap-1 text-muted-foreground text-sm">
          {r.notes.map((n) => (
            <li key={n}>• {n}</li>
          ))}
        </ul>
      )}

      {r.security && Object.keys(r.security).length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">Hardening</h3>
          <div className="flex flex-wrap gap-2">
            {Object.entries(r.security).map(([k, v]) => {
              const good = isGood(v);
              return (
                <span
                  key={k}
                  className={cn(
                    "inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-xs",
                    good === true && "border-emerald-500/40 bg-emerald-500/10",
                    good === false && "border-destructive/40 bg-destructive/10",
                  )}
                >
                  {good === false ? (
                    <ShieldXIcon aria-hidden="true" className="size-3.5 text-destructive" />
                  ) : (
                    <ShieldCheckIcon aria-hidden="true" className="size-3.5 text-emerald-600" />
                  )}
                  {k}: <span className="font-medium">{v}</span>
                </span>
              );
            })}
          </div>
        </div>
      )}

      {r.compiler && Object.keys(r.compiler).length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">Build information</h3>
          <dl className="grid gap-1 text-xs">
            {Object.entries(r.compiler).map(([k, v]) => (
              <div key={k} className="grid grid-cols-[9rem_minmax(0,1fr)] gap-2">
                <dt className="text-muted-foreground">{k}</dt>
                <dd className="break-words font-mono">{v}</dd>
              </div>
            ))}
          </dl>
        </div>
      )}

      {interesting.length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">Interesting strings</h3>
          <div className="grid gap-3 md:grid-cols-2">
            {interesting.map(([cat, vals]) => (
              <div key={cat} className="min-w-0 rounded-md border">
                <div className="flex items-center gap-2 border-b px-3 py-1.5">
                  <Badge className={cn(CATEGORY_TONE[cat])} variant={CATEGORY_TONE[cat] ? undefined : "secondary"}>
                    {catLabel(cat)}
                  </Badge>
                  <span className="text-muted-foreground text-xs">{vals.length}</span>
                </div>
                <ul className="max-h-48 overflow-auto px-3 py-1.5 font-mono text-xs">
                  {vals.map((v) => (
                    <li key={v} className="truncate" title={v}>
                      {v}
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        </div>
      )}

      {r.sections.length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">Sections</h3>
          <div className="overflow-auto rounded-md border">
            <table className="w-full text-xs">
              <thead className="bg-muted/50 text-left text-muted-foreground">
                <tr>
                  <th className="px-3 py-1.5 font-medium">Name</th>
                  <th className="px-3 py-1.5 font-medium">Address</th>
                  <th className="px-3 py-1.5 font-medium">Size</th>
                  <th className="px-3 py-1.5 font-medium">Flags</th>
                  <th className="px-3 py-1.5 font-medium">Entropy</th>
                </tr>
              </thead>
              <tbody className="font-mono">
                {r.sections.map((s) => (
                  <tr key={`${s.name}-${s.addr}-${s.offset}`} className="border-t">
                    <td className="px-3 py-1">{s.name}</td>
                    <td className="px-3 py-1">{hex(s.addr)}</td>
                    <td className="px-3 py-1">{fmtSize(s.size)}</td>
                    <td className="px-3 py-1">{s.flags}</td>
                    <td className="px-3 py-1">
                      <span className="inline-flex items-center gap-2">
                        <span className="h-1.5 w-16 overflow-hidden rounded-full bg-muted">
                          <span
                            className={cn(
                              "block h-full",
                              s.entropy >= 7.2 ? "bg-destructive" : s.entropy >= 6 ? "bg-amber-500" : "bg-primary",
                            )}
                            style={{ width: `${(s.entropy / 8) * 100}%` }}
                          />
                        </span>
                        {s.entropy.toFixed(2)}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {r.imports.length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">
            Imports <span className="font-normal text-muted-foreground">({r.imports.length} libraries)</span>
          </h3>
          <ul className="divide-y rounded-md border text-sm">
            {r.imports.map((im) => (
              <li key={im.library}>
                <button
                  type="button"
                  aria-expanded={openLib === im.library}
                  onClick={() => setOpenLib(openLib === im.library ? null : im.library)}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-accent"
                >
                  <span className="font-mono text-xs">{im.library}</span>
                  <span className="ml-auto text-muted-foreground text-xs">{im.functions.length}</span>
                </button>
                {openLib === im.library && (
                  <div className="flex flex-wrap gap-1 bg-muted/40 px-3 py-2">
                    {im.functions.map((f) => (
                      <code key={f} className="rounded bg-background px-1.5 py-0.5 text-xs">
                        {f}
                      </code>
                    ))}
                  </div>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}

      {r.exports.length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">
            Exports <span className="font-normal text-muted-foreground">({r.exports.length})</span>
          </h3>
          <div className="flex max-h-48 flex-wrap gap-1 overflow-auto">
            {r.exports.slice(0, 500).map((e) => (
              <button
                key={e}
                type="button"
                onClick={() => r.can_disassemble && onDisasm(e)}
                className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs hover:bg-accent"
              >
                {e}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function AndroidView({ report, onExtracted }: { report: ReverseReport; onExtracted: (p: string) => void }) {
  const a = report.apk;
  const [showManifest, setShowManifest] = React.useState(false);
  if (!a) return null;
  async function extract(member: string) {
    try {
      const r = await api.reverseExtract(report.path, member);
      toast.success("Extracted");
      onExtracted(r.path);
    } catch (e) {
      toast.error((e as Error).message);
    }
  }
  const exported = a.components.filter((c) => c.exported);
  return (
    <div className="grid gap-6">
      <dl className="grid grid-cols-2 gap-x-6 gap-y-3 md:grid-cols-4">
        <Field label="Package">
          <span className="font-mono">{a.package || "—"}</span>
        </Field>
        <Field label="Version">
          {[a.version_name, a.version_code && `(${a.version_code})`].filter(Boolean).join(" ") || "—"}
        </Field>
        <Field label="SDK">
          min {a.min_sdk || "?"} · target {a.target_sdk || "?"}
        </Field>
        <Field label="Code">
          {a.dex_files} DEX · {a.classes.toLocaleString()} classes
        </Field>
      </dl>

      {a.findings.length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">Security observations</h3>
          <ul className="grid gap-1.5 text-sm">
            {a.findings.map((f) => (
              <li key={f} className="flex gap-2">
                <AlertTriangleIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-amber-600" />
                {f}
              </li>
            ))}
          </ul>
        </div>
      )}

      {Object.keys(a.flags).length > 0 && (
        <div className="flex flex-wrap gap-2">
          {Object.entries(a.flags).map(([k, v]) => (
            <Badge key={k} variant="outline" className="font-mono">
              {k}={v}
            </Badge>
          ))}
          {a.signed ? <Badge variant="secondary">v1 signature present</Badge> : null}
        </div>
      )}

      {a.frameworks.length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">Frameworks</h3>
          <ul className="grid gap-1 text-sm">
            {a.frameworks.map((f) => (
              <li key={f}>• {f}</li>
            ))}
          </ul>
        </div>
      )}

      <div>
        <h3 className="mb-2 font-semibold text-sm">
          Components{" "}
          <span className="font-normal text-muted-foreground">
            ({exported.length} exported of {a.components.length})
          </span>
        </h3>
        <div className="overflow-auto rounded-md border">
          <table className="w-full text-xs">
            <thead className="bg-muted/50 text-left text-muted-foreground">
              <tr>
                <th className="px-3 py-1.5 font-medium">Type</th>
                <th className="px-3 py-1.5 font-medium">Name</th>
                <th className="px-3 py-1.5 font-medium">Exported</th>
                <th className="px-3 py-1.5 font-medium">Actions / deep links</th>
              </tr>
            </thead>
            <tbody>
              {a.components.map((c) => (
                <tr
                  key={`${c.type}-${c.name}`}
                  className={cn("border-t align-top", c.exported && !c.permission && "bg-amber-500/5")}
                >
                  <td className="px-3 py-1.5">{c.type}</td>
                  <td className="break-all px-3 py-1.5 font-mono">{c.name}</td>
                  <td className="px-3 py-1.5" title={c.why}>
                    {c.exported ? (c.permission ? `yes (needs ${c.permission})` : "yes") : "no"}
                  </td>
                  <td className="break-all px-3 py-1.5 font-mono">
                    {[
                      ...(c.schemes ?? []),
                      ...(c.actions ?? []).map((x) => x.replace("android.intent.action.", "")),
                    ].join(", ")}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      <div className="grid gap-6 md:grid-cols-2">
        <div>
          <h3 className="mb-2 font-semibold text-sm">Permissions ({a.permissions.length})</h3>
          <ul className="max-h-64 overflow-auto font-mono text-xs">
            {a.permissions.map((p) => (
              <li key={p} className="truncate">
                {p}
              </li>
            ))}
          </ul>
        </div>
        <div>
          <h3 className="mb-2 font-semibold text-sm">Native libraries ({a.native_libs.length})</h3>
          {a.native_libs.length === 0 ? (
            <p className="text-muted-foreground text-sm">None.</p>
          ) : (
            <ul className="max-h-64 overflow-auto text-xs">
              {a.native_libs.map((l) => (
                <li key={l} className="flex items-center gap-2 py-0.5">
                  <span className="min-w-0 flex-1 truncate font-mono">{l}</span>
                  <Button size="sm" variant="ghost" className="h-6 px-2" onClick={() => void extract(l)}>
                    <PackageOpenIcon aria-hidden="true" />
                    Analyze
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>

      <div>
        <Button size="sm" variant="outline" onClick={() => setShowManifest(!showManifest)}>
          {showManifest ? "Hide" : "Show"} decoded AndroidManifest.xml
        </Button>
        {showManifest && (
          <pre className="mt-2 max-h-[32rem] overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs">
            {a.manifest_xml}
          </pre>
        )}
      </div>
    </div>
  );
}

function ArchiveView({ report, onExtracted }: { report: ReverseReport; onExtracted: (p: string) => void }) {
  const a = report.archive;
  if (!a) return null;
  async function extract(member: string) {
    try {
      const r = await api.reverseExtract(report.path, member);
      onExtracted(r.path);
    } catch (e) {
      toast.error((e as Error).message);
    }
  }
  return (
    <div className="grid gap-6">
      <dl className="grid grid-cols-2 gap-x-6 gap-y-3 md:grid-cols-4">
        <Field label="Entries">{a.entries.toLocaleString()}</Field>
        <Field label="Classes">{a.classes.toLocaleString()}</Field>
        <Field label="Main class">
          <span className="font-mono">{a.main_class || "—"}</span>
        </Field>
      </dl>
      {a.top_packages && a.top_packages.length > 0 && (
        <div>
          <h3 className="mb-2 font-semibold text-sm">Packages</h3>
          <div className="flex flex-wrap gap-1">
            {a.top_packages.map((p) => (
              <code key={p} className="rounded bg-muted px-1.5 py-0.5 text-xs">
                {p}
              </code>
            ))}
          </div>
        </div>
      )}
      <div>
        <h3 className="mb-2 font-semibold text-sm">Config, keys and nested binaries</h3>
        {a.notable_files.length === 0 ? (
          <p className="text-muted-foreground text-sm">None found.</p>
        ) : (
          <ul className="text-xs">
            {a.notable_files.map((f) => (
              <li key={f} className="flex items-center gap-2 py-0.5">
                <span className="min-w-0 flex-1 truncate font-mono">{f}</span>
                <Button size="sm" variant="ghost" className="h-6 px-2" onClick={() => void extract(f)}>
                  <PackageOpenIcon aria-hidden="true" />
                  Extract
                </Button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function StringsView({
  path,
  onAsk,
  onView,
}: {
  path: string;
  onAsk?: (text: string) => void;
  onView?: (k: string, v: string) => void;
}) {
  const [q, setQ] = React.useState("");
  const [cat, setCat] = React.useState("all");
  const [offset, setOffset] = React.useState(0);
  const [data, setData] = React.useState<{ strings: ReverseString[]; total: number } | null>(null);
  const [busy, setBusy] = React.useState(true);
  const LIMIT = 300;

  React.useEffect(() => {
    let alive = true;
    setBusy(true);
    const t = window.setTimeout(() => {
      api
        .reverseStrings(path, q, cat, offset, LIMIT)
        .then((r) => alive && setData(r))
        .catch((e: Error) => toast.error(e.message))
        .finally(() => alive && setBusy(false));
    }, 250);
    return () => {
      alive = false;
      window.clearTimeout(t);
    };
  }, [path, q, cat, offset]);

  React.useEffect(() => {
    onView?.("Strings filter", [q && `search "${q}"`, cat !== "all" && `category ${cat}`].filter(Boolean).join(", "));
  }, [q, cat, onView]);

  return (
    <div className="grid gap-3">
      <div className="relative">
        <SearchIcon
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
        />
        <Input
          type="search"
          value={q}
          onChange={(e) => {
            setQ(e.target.value);
            setOffset(0);
          }}
          placeholder="Search strings…"
          aria-label="Search strings"
          className="pl-9"
        />
      </div>
      <div className="flex flex-wrap gap-1">
        {STRING_CATEGORIES.map((c) => (
          <button
            key={c}
            type="button"
            aria-pressed={cat === c}
            onClick={() => {
              setCat(c);
              setOffset(0);
            }}
            className={cn(
              "rounded-full border px-2.5 py-0.5 text-xs hover:bg-accent",
              cat === c && "border-foreground bg-foreground text-background hover:bg-foreground",
            )}
          >
            {catLabel(c)}
          </button>
        ))}
        <span className="ml-auto flex items-center gap-1.5 text-muted-foreground text-xs" aria-live="polite">
          {busy && <Loader2Icon aria-hidden="true" className="size-3.5 animate-spin" />}
          {busy ? "Searching…" : data ? `${data.total.toLocaleString()} strings` : ""}
        </span>
        {onAsk && data && data.total > 0 && (
          <Button
            size="sm"
            variant="outline"
            className="h-6 px-2 text-xs"
            onClick={() =>
              onAsk(
                `Review the strings in ${path}${q ? ` matching "${q}"` : ""}${cat !== "all" ? ` in the ${cat} category` : ""} (${data.total} of them; use re_strings with the same filter). Tell me which ones matter for security or understanding the program and why, and find the code that uses the most important ones.`,
              )
            }
          >
            <BotIcon aria-hidden="true" />
            Ask AI
          </Button>
        )}
      </div>
      <div className="max-h-[36rem] overflow-auto rounded-md border">
        <table className="w-full text-xs">
          <tbody className="font-mono">
            {(data?.strings ?? []).map((s) => (
              <tr key={`${s.offset}-${s.encoding}`} className="border-b align-top last:border-0">
                <td className="px-3 py-1 text-muted-foreground">{hex(s.offset)}</td>
                <td className="px-2 py-1">
                  {s.category && (
                    <span className={cn("rounded px-1.5 py-0.5 text-[11px]", CATEGORY_TONE[s.category] ?? "bg-muted")}>
                      {catLabel(s.category)}
                    </span>
                  )}
                </td>
                <td className="w-full whitespace-pre-wrap break-all px-3 py-1">
                  {s.value}
                  {s.encoding === "utf16le" && <span className="ml-2 text-muted-foreground">utf-16</span>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!busy && data && data.strings.length === 0 && (
          <p className="p-4 text-muted-foreground text-sm">No strings match.</p>
        )}
      </div>
      {data && data.total > LIMIT && (
        <div className="flex items-center gap-2 text-xs">
          <Button
            size="sm"
            variant="outline"
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - LIMIT))}
          >
            Previous
          </Button>
          <span className="text-muted-foreground">
            {offset + 1}–{Math.min(offset + LIMIT, data.total)} of {data.total.toLocaleString()}
          </span>
          <Button
            size="sm"
            variant="outline"
            disabled={offset + LIMIT >= data.total}
            onClick={() => setOffset(offset + LIMIT)}
          >
            Next
          </Button>
        </div>
      )}
    </div>
  );
}

function FunctionsView({ path, onDisasm }: { path: string; onDisasm: (t: string) => void }) {
  const [q, setQ] = React.useState("");
  const [data, setData] = React.useState<{ functions: ReverseFunction[]; total: number } | null>(null);
  React.useEffect(() => {
    let alive = true;
    const t = window.setTimeout(() => {
      api
        .reverseFunctions(path, q)
        .then((r) => alive && setData(r))
        .catch((e: Error) => toast.error(e.message));
    }, 250);
    return () => {
      alive = false;
      window.clearTimeout(t);
    };
  }, [path, q]);
  return (
    <div className="grid gap-3">
      <div className="flex items-center gap-3">
        <div className="relative flex-1">
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
          />
          <Input
            type="search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Filter: main. · auth · license · crypt · password"
            aria-label="Filter functions"
            className="pl-9"
          />
        </div>
        {data && <span className="text-muted-foreground text-xs">{data.total.toLocaleString()} functions</span>}
      </div>
      <div className="max-h-[36rem] overflow-auto rounded-md border">
        <table className="w-full text-xs">
          <tbody className="font-mono">
            {(data?.functions ?? []).map((f) => (
              <tr key={`${f.addr}-${f.name}`} className="border-b last:border-0 hover:bg-accent">
                <td className="px-3 py-1 text-muted-foreground">{hex(f.addr)}</td>
                <td className="w-full px-3 py-1">
                  <button
                    type="button"
                    className="break-all text-left hover:text-primary hover:underline"
                    onClick={() => onDisasm(f.name)}
                  >
                    {f.name}
                  </button>
                </td>
                <td className="px-3 py-1 text-right text-muted-foreground">{f.size ? `${f.size} B` : ""}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {data && data.functions.length === 0 && (
          <p className="p-4 text-muted-foreground text-sm">
            No named functions. Disassemble from the entry point or an address instead.
          </p>
        )}
      </div>
    </div>
  );
}

function DisasmView({
  path,
  target,
  onTarget,
  onAsk,
  onView,
}: {
  path: string;
  target: string;
  onTarget: (t: string) => void;
  onAsk?: (text: string) => void;
  onView?: (k: string, v: string) => void;
}) {
  const [input, setInput] = React.useState(target);
  const [data, setData] = React.useState<ReverseDisassembly | null>(null);
  const [error, setError] = React.useState("");
  const [loading, setLoading] = React.useState(false);
  const [history, setHistory] = React.useState<string[]>([]);

  React.useEffect(() => {
    setInput(target);
    let alive = true;
    setLoading(true);
    setError("");
    api
      .reverseDisasm(path, target)
      .then((d) => alive && setData(d))
      .catch((e: Error) => {
        if (alive) {
          setError(e.message);
          setData(null);
        }
      })
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, [path, target]);

  React.useEffect(() => {
    onView?.(
      "Function on screen",
      data ? `${data.function || target} at ${hex(data.start)} (${data.instructions.length} instructions shown)` : "",
    );
  }, [data, target, onView]);

  function go(t: string) {
    setHistory((h) => [...h, target]);
    onTarget(t);
  }

  return (
    <div className="grid gap-3">
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (input.trim()) go(input.trim());
        }}
      >
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={history.length === 0}
          onClick={() => {
            const prev = history[history.length - 1];
            setHistory((h) => h.slice(0, -1));
            if (prev) onTarget(prev);
          }}
        >
          Back
        </Button>
        <Input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Function name, 0x address or entry"
          aria-label="Disassembly target"
          className="h-8 font-mono text-sm"
        />
        <Button type="submit" size="sm">
          Disassemble
        </Button>
        {onAsk && data && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() =>
              onAsk(
                `Explain ${data.function || target} at ${hex(data.start)}: what it does, its inputs and outputs, the branches that matter and the calls it makes (${data.calls.slice(0, 12).join(", ") || "none"}). Then give short pseudo-code and point out anything security-relevant.`,
              )
            }
          >
            <BotIcon aria-hidden="true" />
            Explain
          </Button>
        )}
      </form>
      {loading ? (
        <p className="text-muted-foreground text-sm">Disassembling…</p>
      ) : error ? (
        <p className="text-destructive text-sm">{error}</p>
      ) : data ? (
        <>
          <div className="flex flex-wrap items-center gap-2 text-muted-foreground text-xs">
            <span className="font-mono text-foreground">{data.function || target}</span>
            <span>@ {hex(data.start)}</span>
            <span>· {data.arch}</span>
            <span>
              · {data.instructions.length} instructions{data.truncated ? " (truncated)" : ""}
            </span>
          </div>
          {data.calls.length > 0 && (
            <div className="flex flex-wrap items-center gap-1 text-xs">
              <span className="text-muted-foreground">Calls:</span>
              {data.calls.map((c) => (
                <button
                  key={c}
                  type="button"
                  onClick={() => !c.includes("!") && !c.startsWith("(") && go(c)}
                  className="rounded bg-muted px-1.5 py-0.5 font-mono hover:bg-accent"
                  title={c.includes("!") ? "Imported function" : "Disassemble"}
                >
                  {c}
                </button>
              ))}
            </div>
          )}
          <div className="max-h-[40rem] overflow-auto rounded-md border bg-muted/20">
            <table className="w-full font-mono text-xs">
              <tbody>
                {data.instructions.map((ins) => (
                  <tr key={ins.addr} className="hover:bg-accent/60">
                    <td className="select-all px-3 py-0.5 text-muted-foreground">{ins.addr.toString(16)}</td>
                    <td className="hidden px-2 py-0.5 text-muted-foreground/70 md:table-cell">{ins.bytes}</td>
                    <td
                      className={cn(
                        "w-full whitespace-pre px-3 py-0.5",
                        ins.kind === "call" && "text-sky-700 dark:text-sky-300",
                        ins.kind === "jump" && "text-amber-700 dark:text-amber-300",
                        ins.kind === "ret" && "text-destructive",
                      )}
                    >
                      {ins.text}
                      {ins.target && (ins.kind === "call" || ins.kind === "jump") && (
                        <button
                          type="button"
                          className="ml-3 text-muted-foreground hover:text-primary hover:underline"
                          onClick={() => !ins.target?.includes("!") && go(ins.target ?? "")}
                        >
                          → {ins.target}
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      ) : null}
    </div>
  );
}

function HexView({ path, size }: { path: string; size: number }) {
  const [offset, setOffset] = React.useState(0);
  const [input, setInput] = React.useState("0x0");
  const [dump, setDump] = React.useState("");
  const LEN = 2048;
  React.useEffect(() => {
    let alive = true;
    api
      .reverseHex(path, offset, LEN)
      .then((r) => alive && setDump(r.dump))
      .catch((e: Error) => toast.error(e.message));
    return () => {
      alive = false;
    };
  }, [path, offset]);
  return (
    <div className="grid gap-3">
      <form
        className="flex items-center gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          const v = input.trim().toLowerCase();
          const n = v.startsWith("0x") ? Number.parseInt(v.slice(2), 16) : Number.parseInt(v, 10);
          if (!Number.isNaN(n)) setOffset(Math.max(0, Math.min(n, size)));
        }}
      >
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={offset === 0}
          onClick={() => setOffset(Math.max(0, offset - LEN))}
        >
          Previous
        </Button>
        <Input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          aria-label="Offset"
          className="h-8 w-40 font-mono text-sm"
        />
        <Button type="submit" size="sm">
          Go
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={offset + LEN >= size}
          onClick={() => setOffset(offset + LEN)}
        >
          Next
        </Button>
        <span className="ml-auto text-muted-foreground text-xs">
          {hex(offset)} – {hex(Math.min(offset + LEN, size))} of {fmtSize(size)}
        </span>
      </form>
      <pre className="max-h-[40rem] overflow-auto rounded-md border bg-muted/20 p-3 font-mono text-xs leading-5">
        {dump}
      </pre>
    </div>
  );
}
