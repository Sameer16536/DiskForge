import { useCallback, useEffect, useRef, useState } from "react";
import type { PrefillTarget } from "@/App";
import {
  extractApiError,
  fetchQuarantineAndTrusted,
  formatBytes,
  inspectArchiveEntry,
  isAbortError,
  openInspectionInEditor,
  restoreQuarantinedItem,
  scanForViruses,
  trustHash,
  type QuarantineResponse,
  type ScanFileResult,
  type ScanReport,
  type StaticInspectReport,
} from "@/api/maintenance";
import { formatShortPath } from "@/utils/pathFormat";
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Copy,
  FileSearch,
  FileWarning,
  Info,
  Loader2,
  Lock,
  RotateCcw,
  ShieldAlert,
  ShieldCheck,
  X,
} from "lucide-react";
import { toast } from "sonner";

interface VirusScannerTabProps {
  prefillTarget?: PrefillTarget | null;
}

/**
 * Self-contained 1Hz timer so incrementing elapsed seconds does not re-render
 * the entire scan report list, quarantine panel, or allowlist every second.
 */
function ElapsedCounter({ running }: { running: boolean }) {
  const [elapsedSec, setElapsedSec] = useState(0);

  useEffect(() => {
    if (!running) {
      setElapsedSec(0);
      return;
    }
    const timer = setInterval(() => setElapsedSec((s) => s + 1), 1000);
    return () => clearInterval(timer);
  }, [running]);

  return <span className="font-mono tabular-nums">{elapsedSec}s</span>;
}

/**
 * VirusScannerTab invokes Windows Defender (MpCmdRun.exe) or ClamAV, displays live
 * scan progress, explains the exact verification method & signature version, lists
 * internal .rar entries (highlighting executables/scripts), and provides raw engine
 * proof + false-positive allowlist management.
 */
export function VirusScannerTab({ prefillTarget }: VirusScannerTabProps) {
  const [targetPath, setTargetPath] = useState("");
  const [rarOnly, setRarOnly] = useState(true);
  const [includeSHA256, setIncludeSHA256] = useState(true);
  const [loading, setLoading] = useState(false);
  const [report, setReport] = useState<ScanReport | null>(null);
  const [expandedFile, setExpandedFile] = useState<string | null>(null);
  const [quarantineData, setQuarantineData] =
    useState<QuarantineResponse | null>(null);
  const [inspectingKey, setInspectingKey] = useState<string | null>(null);
  const [staticReport, setStaticReport] = useState<StaticInspectReport | null>(
    null,
  );
  const [trustingHash, setTrustingHash] = useState<string | null>(null);
  const [restoringItem, setRestoringItem] = useState<string | null>(null);

  const scanAbortRef = useRef<AbortController | null>(null);
  const inspectAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    return () => {
      scanAbortRef.current?.abort();
      inspectAbortRef.current?.abort();
    };
  }, []);

  useEffect(() => {
    if (prefillTarget?.path) {
      setTargetPath(prefillTarget.path);
      if (
        prefillTarget.kind === "file" ||
        prefillTarget.path.toLowerCase().endsWith(".rar")
      ) {
        setRarOnly(false);
      } else if (prefillTarget.kind === "folder") {
        setRarOnly(true);
      }
    }
  }, [prefillTarget]);

  useEffect(() => {
    if (!staticReport) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setStaticReport(null);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [staticReport]);

  const refreshQuarantine = useCallback(async () => {
    try {
      const q = await fetchQuarantineAndTrusted();
      setQuarantineData(q);
    } catch {
      // Ignore if backend is offline on initial render
    }
  }, []);

  useEffect(() => {
    void refreshQuarantine();
  }, [refreshQuarantine]);

  async function handleScan(e: React.FormEvent) {
    e.preventDefault();
    if (!targetPath.trim()) {
      toast.error("Target path is required");
      return;
    }

    scanAbortRef.current?.abort();
    const controller = new AbortController();
    scanAbortRef.current = controller;

    setLoading(true);
    setExpandedFile(null);
    try {
      const res = await scanForViruses(
        {
          target_path: targetPath.trim(),
          rar_only: rarOnly,
          include_sha256: includeSHA256,
        },
        controller.signal,
      );
      setReport(res);
      if (res.results.length === 1) {
        setExpandedFile(res.results[0].file_path);
      }
      if (res.infected_count > 0) {
        toast.error(`Threat detected in ${res.infected_count} file(s)!`);
      } else {
        toast.success(
          `Verified ${res.total_files} file(s) clean with ${res.engine}`,
        );
      }
    } catch (err: unknown) {
      if (isAbortError(err)) return;
      toast.error(extractApiError(err, "Virus scan failed"));
    } finally {
      if (scanAbortRef.current === controller) {
        setLoading(false);
      }
    }
  }

  function copyText(value: string, successMsg: string) {
    void navigator.clipboard
      .writeText(value)
      .then(() => toast.success(successMsg))
      .catch(() => toast.error("Failed to copy to clipboard"));
  }

  async function handleInspectEntry(archivePath: string, entryPath: string) {
    inspectAbortRef.current?.abort();
    const controller = new AbortController();
    inspectAbortRef.current = controller;

    const key = `${archivePath}::${entryPath}`;
    setInspectingKey(key);
    try {
      const res = await inspectArchiveEntry(
        archivePath,
        entryPath,
        controller.signal,
      );
      setStaticReport(res);
    } catch (err: unknown) {
      if (isAbortError(err)) return;
      toast.error(extractApiError(err, "Static inspection failed"));
    } finally {
      if (inspectAbortRef.current === controller) {
        setInspectingKey(null);
      }
    }
  }

  async function handleTrustHash(hash: string, filePath: string) {
    const confirmed = window.confirm(
      `Trust SHA-256 ${hash.slice(0, 12)}... for "${filePath}" as a false positive?`,
    );
    if (!confirmed) return;

    setTrustingHash(hash);
    try {
      await trustHash(hash, filePath);
      toast.success("Added SHA-256 to false-positive allowlist");
      await refreshQuarantine();
    } catch (err: unknown) {
      toast.error(extractApiError(err, "Failed to trust SHA-256 hash"));
    } finally {
      setTrustingHash(null);
    }
  }

  async function handleRestoreQuarantined(item: string) {
    const confirmed = window.confirm(
      `Restore "${item}" from Windows Defender quarantine back to disk?`,
    );
    if (!confirmed) return;

    setRestoringItem(item);
    try {
      const res = await restoreQuarantinedItem(item);
      toast.success(res.output || "Restored from quarantine");
      await refreshQuarantine();
    } catch (err: unknown) {
      toast.error(extractApiError(err, "Restore failed"));
    } finally {
      setRestoringItem(null);
    }
  }

  return (
    <div className="space-y-6">
      {/* Scan Form */}
      <form
        onSubmit={handleScan}
        className="rounded-lg border border-[#252B37] bg-[#151922] p-5"
      >
        <div className="grid grid-cols-1 gap-4 md:grid-cols-12 md:items-end">
          <div className="md:col-span-6">
            <label
              htmlFor="scan-target-path"
              className="mb-1.5 block text-xs font-medium text-slate-300"
            >
              File or directory to scan
            </label>
            <input
              id="scan-target-path"
              type="text"
              value={targetPath}
              onChange={(e) => setTargetPath(e.target.value)}
              placeholder="D:\Downloads\Rars or D:\Downloads\archive.rar"
              className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
            />
          </div>

          <div className="flex items-center gap-2 md:col-span-2 md:pb-2">
            <input
              id="rar-only"
              type="checkbox"
              checked={rarOnly}
              onChange={(e) => setRarOnly(e.target.checked)}
              className="h-4 w-4 rounded border-[#252B37] bg-[#0B0D12] text-blue-500"
            />
            <label htmlFor="rar-only" className="text-sm text-slate-300">
              .rar only
            </label>
          </div>

          <div className="flex items-center gap-2 md:col-span-2 md:pb-2">
            <input
              id="include-sha"
              type="checkbox"
              checked={includeSHA256}
              onChange={(e) => setIncludeSHA256(e.target.checked)}
              className="h-4 w-4 rounded border-[#252B37] bg-[#0B0D12] text-blue-500"
            />
            <label htmlFor="include-sha" className="text-sm text-slate-300">
              SHA-256 hash
            </label>
          </div>

          <div className="md:col-span-2">
            <button
              type="submit"
              disabled={loading}
              className="flex w-full items-center justify-center gap-2 rounded-md bg-emerald-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-emerald-500 disabled:opacity-50"
            >
              {loading ? (
                <>
                  <Loader2 className="h-4 w-4 animate-spin" />
                  Scanning (<ElapsedCounter running={loading} />)
                </>
              ) : (
                <>
                  <ShieldCheck className="h-4 w-4" />
                  Run scan
                </>
              )}
            </button>
          </div>
        </div>

        {/* Live Scan Progress Indicator */}
        {loading && (
          <div className="mt-4 rounded-md border border-blue-500/30 bg-blue-500/10 p-3.5 text-xs text-blue-200">
            <div className="flex items-center justify-between font-medium">
              <span className="flex items-center gap-2">
                <Loader2 className="h-3.5 w-3.5 animate-spin text-blue-400" />
                Scanning target with Windows Defender &amp; inspecting archive contents...
              </span>
              <span className="text-blue-300">
                <ElapsedCounter running={loading} /> elapsed
              </span>
            </div>
            <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[#0B0D12]">
              <div className="h-full w-1/3 animate-pulse rounded-full bg-blue-500" />
            </div>
            <div className="mt-2 text-[11px] text-slate-400">
              Large archives (10 GB+) take 30–90s because SHA-256 hashes every byte and Defender scans archive streams.
            </div>
          </div>
        )}
      </form>

      {/* Transparent Method & Verification Explainer */}
      <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4 text-xs text-slate-300">
        <div className="flex items-start gap-2.5">
          <Info className="mt-0.5 h-4 w-4 shrink-0 text-blue-400" />
          <div className="space-y-1">
            <div className="font-semibold text-slate-100">
              How verification works (no silent black-box scanning)
            </div>
            <p className="text-slate-400">
              Each file is hashed with <strong>SHA-256</strong>, scanned directly by{" "}
              <code className="rounded bg-[#0B0D12] px-1 py-0.5 text-slate-200">
                MpCmdRun.exe -Scan -ScanType 3 -DisableRemediation
              </code>{" "}
              (so flagged files are reported to you without silent deletion), and for{" "}
              <code className="rounded bg-[#0B0D12] px-1 py-0.5 text-slate-200">
                .rar
              </code>{" "}
              files we list internal contents via{" "}
              <code className="rounded bg-[#0B0D12] px-1 py-0.5 text-slate-200">
                UnRAR.exe lb
              </code>{" "}
              to surface any executables or scripts inside before you extract.
            </p>
          </div>
        </div>
      </div>

      {!report && !loading && (
        <div className="rounded-lg border border-dashed border-[#252B37] bg-[#151922]/50 px-6 py-10 text-center">
          <ShieldCheck className="mx-auto h-8 w-8 text-slate-500" />
          <div className="mt-3 text-sm font-medium text-slate-200">
            Scan a file or folder before extracting
          </div>
          <p className="mt-1 text-xs text-slate-400">
            Inspects archives without extracting executables to disk and lets you analyze binary capabilities safely in memory.
          </p>
        </div>
      )}

      {report && (
        <>
          {/* Summary KPIs + Engine Metadata */}
          <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">
                Engine &amp; definitions
              </div>
              <div className="mt-1 text-lg font-semibold uppercase text-blue-400">
                {report.engine}
              </div>
              <div className="mt-1 text-[11px] text-slate-400">
                {report.signature_version
                  ? `Sig v${report.signature_version}`
                  : `${report.total_files} file(s)`}{" "}
                · {(report.duration_ms / 1000).toFixed(1)}s
              </div>
            </div>
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">Clean</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-emerald-400">
                {report.clean_count}
              </div>
            </div>
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">Infected</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-red-400">
                {report.infected_count}
              </div>
            </div>
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">Errors</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-amber-400">
                {report.error_count}
              </div>
            </div>
          </div>

          {/* Scanned Files + Expandable Proof */}
          <div className="space-y-3">
            {report.results.length === 0 ? (
              <div className="rounded-lg border border-[#252B37] bg-[#151922] py-8 text-center text-xs text-slate-500">
                No matching files found at {report.target_path}.
              </div>
            ) : (
              report.results.map((item: ScanFileResult) => {
                const short = formatShortPath(item.file_path, 48);
                const isExpanded = expandedFile === item.file_path;
                const itemSha = item.sha256;
                return (
                  <div
                    key={item.file_path}
                    className="rounded-lg border border-[#252B37] bg-[#151922]"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-3 p-4">
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2.5">
                          <span
                            className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-medium ${item.status === "clean"
                              ? "bg-emerald-500/15 text-emerald-300"
                              : item.status === "infected"
                                ? "bg-red-500/15 text-red-300"
                                : "bg-amber-500/15 text-amber-300"
                              }`}
                          >
                            {item.status === "clean" ? (
                              <CheckCircle2 className="h-3.5 w-3.5" />
                            ) : (
                              <ShieldAlert className="h-3.5 w-3.5" />
                            )}
                            {item.status}
                          </span>
                          <span
                            className="truncate text-sm font-medium text-slate-100"
                            title={item.file_path}
                          >
                            {short.name}
                          </span>
                        </div>
                        <div className="mt-1 flex flex-wrap items-center gap-3 font-mono text-[11px] text-slate-500">
                          <span>{short.parent}</span>
                          <span className="tabular-nums text-slate-400">
                            {formatBytes(item.size_bytes)}
                          </span>
                          <span className="tabular-nums">
                            {(item.duration_ms / 1000).toFixed(2)}s
                          </span>
                          {item.archive_total_entries ? (
                            <span className="text-blue-400">
                              {item.archive_total_entries.toLocaleString()} items inside archive
                            </span>
                          ) : null}
                          {item.risky_files && item.risky_files.length > 0 ? (
                            <span className="flex items-center gap-1 text-amber-300">
                              <FileWarning className="h-3 w-3" />
                              {item.risky_files.length} executable/script file(s) inside
                            </span>
                          ) : null}
                        </div>
                      </div>

                      <div className="flex items-center gap-2">
                        {item.status === "infected" && itemSha && (
                          <button
                            type="button"
                            disabled={trustingHash === itemSha}
                            onClick={() =>
                              void handleTrustHash(itemSha, item.file_path)
                            }
                            className="rounded border border-amber-500/40 bg-amber-500/15 px-2.5 py-1 text-xs font-medium text-amber-300 hover:bg-amber-500/25 disabled:opacity-50"
                          >
                            {trustingHash === itemSha
                              ? "Trusting..."
                              : "Trust false positive"}
                          </button>
                        )}
                        <button
                          type="button"
                          aria-expanded={isExpanded}
                          onClick={() =>
                            setExpandedFile(isExpanded ? null : item.file_path)
                          }
                          className="flex items-center gap-1 rounded border border-[#252B37] bg-[#0B0D12] px-2.5 py-1 text-xs text-slate-300 hover:border-slate-600"
                        >
                          {isExpanded ? (
                            <>
                              Hide proof <ChevronUp className="h-3.5 w-3.5" />
                            </>
                          ) : (
                            <>
                              Inspect proof{" "}
                              <ChevronDown className="h-3.5 w-3.5" />
                            </>
                          )}
                        </button>
                      </div>
                    </div>

                    {isExpanded && (
                      <div className="space-y-4 border-t border-[#252B37] bg-[#0B0D12] p-4 text-xs">
                        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                          <div className="space-y-2">
                            <div className="font-medium text-slate-300">
                              Engine command &amp; raw output (exit code{" "}
                              {item.exit_code})
                            </div>
                            {item.command_executed && (
                              <div className="break-all rounded border border-[#252B37] bg-[#151922] p-2.5 font-mono text-[11px] text-slate-300">
                                {item.command_executed}
                              </div>
                            )}
                            <div className="max-h-36 overflow-y-auto whitespace-pre-wrap rounded border border-[#252B37] bg-[#151922] p-2.5 font-mono text-[11px] text-emerald-300">
                              {item.raw_output || "(no stdout returned)"}
                            </div>
                            {itemSha && (
                              <div className="flex items-center justify-between gap-2 rounded border border-[#252B37] bg-[#151922] p-2.5">
                                <span className="truncate font-mono text-[11px] text-slate-300">
                                  SHA-256: {itemSha}
                                </span>
                                <button
                                  type="button"
                                  onClick={() =>
                                    copyText(itemSha, "SHA-256 copied")
                                  }
                                  className="flex shrink-0 items-center gap-1 rounded border border-[#252B37] px-2 py-0.5 text-[11px] text-slate-300 hover:bg-[#252B37]"
                                >
                                  <Copy className="h-3 w-3" /> Copy
                                </button>
                              </div>
                            )}
                          </div>

                          <div className="space-y-2">
                            <div className="font-medium text-slate-300">
                              Archive contents inspected (
                              {item.archive_total_entries ?? 0} total)
                            </div>
                            {item.risky_files && item.risky_files.length > 0 && (
                              <div className="rounded border border-amber-500/30 bg-amber-500/10 p-2.5">
                                <div className="mb-1.5 flex items-center gap-1.5 font-medium text-amber-300">
                                  <AlertTriangle className="h-3.5 w-3.5" />
                                  Executables &amp; scripts inside archive (click to inspect without running):
                                </div>
                                <div className="max-h-32 space-y-1 overflow-y-auto font-mono text-[11px] text-amber-200">
                                  {item.risky_files.map((rf) => {
                                    const key = `${item.file_path}::${rf}`;
                                    return (
                                      <div
                                        key={rf}
                                        className="flex items-center justify-between gap-2 rounded bg-[#0B0D12]/60 px-2 py-1"
                                      >
                                        <span className="truncate" title={rf}>
                                          {formatShortPath(rf, 36).name}
                                        </span>
                                        <button
                                          type="button"
                                          disabled={inspectingKey === key}
                                          onClick={() =>
                                            void handleInspectEntry(
                                              item.file_path,
                                              rf,
                                            )
                                          }
                                          className="flex shrink-0 items-center gap-1 rounded border border-amber-500/40 bg-amber-500/20 px-2 py-0.5 font-sans text-[11px] font-medium text-amber-200 hover:bg-amber-500/30 disabled:opacity-50"
                                        >
                                          {inspectingKey === key ? (
                                            <Loader2 className="h-3 w-3 animate-spin" />
                                          ) : (
                                            <FileSearch className="h-3 w-3" />
                                          )}
                                          Inspect behavior
                                        </button>
                                      </div>
                                    );
                                  })}
                                </div>
                              </div>
                            )}
                            <div className="max-h-36 overflow-y-auto rounded border border-[#252B37] bg-[#151922] p-2.5 font-mono text-[11px] text-slate-400">
                              {item.archive_entries &&
                                item.archive_entries.length > 0
                                ? item.archive_entries.map((entry) => (
                                  <div key={entry} className="truncate">
                                    {entry}
                                  </div>
                                ))
                                : "Not a .rar archive or encrypted/header-locked."}
                            </div>
                          </div>
                        </div>
                      </div>
                    )}
                  </div>
                );
              })
            )}
          </div>
        </>
      )}

      {/* False-Positive Allowlist & Windows Defender Quarantine */}
      {quarantineData && (
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
          <div className="rounded-lg border border-[#252B37] bg-[#151922] p-5">
            <h3 className="mb-1.5 text-sm font-semibold text-slate-100">
              False-positive SHA-256 allowlist (
              {quarantineData.trusted_hashes.length})
            </h3>
            <p className="mb-3 text-xs text-slate-400">
              Archives matching these SHA-256 hashes bypass AV blocks during RAR extraction.
            </p>
            {quarantineData.trusted_hashes.length === 0 ? (
              <div className="text-xs text-slate-500">
                No trusted hashes yet.
              </div>
            ) : (
              <div className="space-y-2">
                {quarantineData.trusted_hashes.map((entry) => (
                  <div
                    key={entry.sha256}
                    className="rounded border border-[#252B37] bg-[#0B0D12] p-2.5 text-xs"
                  >
                    <div className="break-all font-mono text-amber-300">
                      {entry.sha256}
                    </div>
                    {entry.note && (
                      <div className="mt-0.5 text-slate-400">{entry.note}</div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="rounded-lg border border-[#252B37] bg-[#151922] p-5">
            <div className="mb-1.5 flex items-center justify-between">
              <h3 className="text-sm font-semibold text-slate-100">
                Windows Defender quarantine
              </h3>
              <button
                type="button"
                onClick={() => void refreshQuarantine()}
                className="flex items-center gap-1 rounded border border-[#252B37] px-2 py-1 text-xs text-slate-300 hover:bg-[#252B37]"
              >
                <RotateCcw className="h-3 w-3" /> Refresh
              </button>
            </div>
            <p className="mb-3 text-xs text-slate-400">
              Inspect or restore files isolated by Windows Defender real-time protection.
            </p>
            {quarantineData.quarantine.requires_admin ? (
              <div className="flex items-start gap-2.5 rounded-md border border-amber-500/30 bg-amber-500/10 p-3 text-xs text-amber-200">
                <Lock className="mt-0.5 h-4 w-4 shrink-0 text-amber-400" />
                <div>
                  <div className="font-medium">
                    Administrator privileges required
                  </div>
                  <div className="mt-0.5 text-amber-200/80">
                    Windows blocks reading Defender&apos;s quarantine store from a standard user session. Start the backend from an elevated Administrator PowerShell to list or restore quarantined files.
                  </div>
                </div>
              </div>
            ) : quarantineData.quarantine.items.length === 0 ? (
              <div className="text-xs text-slate-500">
                {quarantineData.quarantine.raw_output ||
                  "No quarantined items detected."}
              </div>
            ) : (
              <div className="space-y-2">
                {quarantineData.quarantine.items.map((qItem) => (
                  <div
                    key={qItem}
                    className="flex items-center justify-between gap-2 rounded border border-[#252B37] bg-[#0B0D12] p-2.5 text-xs"
                  >
                    <span className="truncate font-mono text-slate-300">
                      {qItem}
                    </span>
                    <button
                      type="button"
                      disabled={restoringItem === qItem}
                      onClick={() => void handleRestoreQuarantined(qItem)}
                      className="shrink-0 rounded bg-emerald-500/20 px-2 py-1 text-[11px] font-semibold text-emerald-300 hover:bg-emerald-500/30 disabled:opacity-50"
                    >
                      {restoringItem === qItem ? "Restoring..." : "Restore"}
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Static Behavior Inspector Modal (Zero-Execution) */}
      {staticReport && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Static behavior analysis"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-[1px]"
        >
          <div className="max-h-[85vh] w-full max-w-2xl overflow-y-auto rounded-lg border border-[#252B37] bg-[#151922] p-6 shadow-2xl">
            <div className="flex items-start justify-between gap-3 border-b border-[#252B37] pb-4">
              <div>
                <div className="flex items-center gap-2">
                  <span
                    className={`rounded-full px-2.5 py-0.5 text-xs font-semibold uppercase ${staticReport.risk_level === "high"
                      ? "bg-red-500/15 text-red-300"
                      : staticReport.risk_level === "medium"
                        ? "bg-amber-500/15 text-amber-300"
                        : "bg-emerald-500/15 text-emerald-300"
                      }`}
                  >
                    {staticReport.risk_level} risk
                  </span>
                  <h3 className="text-sm font-semibold text-slate-100">
                    Static behavior analysis (zero execution)
                  </h3>
                </div>
                <div className="mt-1 font-mono text-xs text-slate-400">
                  {staticReport.entry_path}
                </div>
              </div>
              <button
                type="button"
                aria-label="Close static analysis modal"
                onClick={() => setStaticReport(null)}
                className="rounded p-1 text-slate-400 hover:bg-[#252B37] hover:text-white"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 space-y-4 text-xs">
              <div className="rounded-md border border-[#252B37] bg-[#0B0D12] p-3 text-slate-200">
                {staticReport.summary}
              </div>

              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <div className="rounded border border-[#252B37] bg-[#0B0D12] p-2.5">
                  <div className="text-slate-500">Type</div>
                  <div className="mt-0.5 font-medium text-slate-200">
                    {staticReport.kind === "pe_binary"
                      ? staticReport.is_dll
                        ? "Windows DLL"
                        : "Windows EXE"
                      : staticReport.kind}
                  </div>
                </div>
                <div className="rounded border border-[#252B37] bg-[#0B0D12] p-2.5">
                  <div className="text-slate-500">Architecture</div>
                  <div className="mt-0.5 font-medium text-slate-200">
                    {staticReport.architecture || "-"}
                  </div>
                </div>
                <div className="rounded border border-[#252B37] bg-[#0B0D12] p-2.5">
                  <div className="text-slate-500">Size</div>
                  <div className="mt-0.5 font-medium tabular-nums text-slate-200">
                    {formatBytes(staticReport.size_bytes)}
                  </div>
                </div>
                <div className="rounded border border-[#252B37] bg-[#0B0D12] p-2.5">
                  <div className="text-slate-500">Compiled</div>
                  <div className="mt-0.5 font-medium text-slate-200">
                    {staticReport.compile_time || "-"}
                  </div>
                </div>
              </div>

              {staticReport.capabilities.length > 0 && (
                <div>
                  <div className="mb-1.5 font-medium text-slate-300">
                    Detected capabilities
                  </div>
                  <div className="space-y-1.5">
                    {staticReport.capabilities.map((cap, idx) => (
                      <div
                        key={`${cap.category}-${idx}`}
                        className="flex items-center justify-between rounded border border-[#252B37] bg-[#0B0D12] px-3 py-2"
                      >
                        <span className="text-slate-200">{cap.evidence}</span>
                        <span
                          className={`rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${cap.severity === "high"
                            ? "bg-red-500/15 text-red-300"
                            : "bg-amber-500/15 text-amber-300"
                            }`}
                        >
                          {cap.severity}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {staticReport.imported_dlls &&
                staticReport.imported_dlls.length > 0 && (
                  <div>
                    <div className="mb-1.5 font-medium text-slate-300">
                      Imported system DLLs ({staticReport.imported_dlls.length})
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {staticReport.imported_dlls.map((dll) => (
                        <span
                          key={dll}
                          className="rounded border border-[#252B37] bg-[#0B0D12] px-2 py-0.5 font-mono text-[11px] text-slate-300"
                        >
                          {dll}
                        </span>
                      ))}
                    </div>
                  </div>
                )}

              {staticReport.extracted_urls &&
                staticReport.extracted_urls.length > 0 && (
                  <div>
                    <div className="mb-1.5 font-medium text-slate-300">
                      Embedded URLs found ({staticReport.extracted_urls.length})
                    </div>
                    <div className="max-h-28 space-y-1 overflow-y-auto rounded border border-[#252B37] bg-[#0B0D12] p-2.5 font-mono text-[11px] text-amber-300">
                      {staticReport.extracted_urls.map((u) => (
                        <div key={u} className="break-all">
                          {u}
                        </div>
                      ))}
                    </div>
                  </div>
                )}

              {staticReport.script_preview && (
                <div>
                  <div className="mb-1.5 font-medium text-slate-300">
                    Script source preview (read-only)
                  </div>
                  <pre className="max-h-48 overflow-auto rounded border border-[#252B37] bg-[#0B0D12] p-3 font-mono text-[11px] text-slate-300">
                    {staticReport.script_preview}
                  </pre>
                </div>
              )}

              {staticReport.readable_strings &&
                staticReport.readable_strings.length > 0 && (
                  <div>
                    <div className="mb-1.5 font-medium text-slate-300">
                      Extracted readable strings (
                      {staticReport.readable_strings.length})
                    </div>
                    <pre className="max-h-36 overflow-auto rounded border border-[#252B37] bg-[#0B0D12] p-3 font-mono text-[11px] text-slate-400">
                      {staticReport.readable_strings.join("\n")}
                    </pre>
                  </div>
                )}

              {staticReport.ai_report_text && (
                <div className="flex flex-wrap items-center gap-2 border-t border-[#252B37] pt-3">
                  <button
                    type="button"
                    onClick={() =>
                      copyText(
                        staticReport.ai_report_text || "",
                        "Copied full report for AI review",
                      )
                    }
                    className="flex items-center gap-1.5 rounded-md bg-blue-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-blue-500"
                  >
                    <Copy className="h-3.5 w-3.5" />
                    Copy report for AI
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      const text = staticReport.ai_report_text || "";
                      void openInspectionInEditor(
                        "notepad",
                        staticReport.entry_path,
                        text,
                      )
                        .then((r) =>
                          toast.success(`Opened in Notepad (${r.path})`),
                        )
                        .catch((e) =>
                          toast.error(
                            extractApiError(e, "Could not open Notepad"),
                          ),
                        );
                    }}
                    className="rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-1.5 text-xs font-medium text-slate-200 hover:border-slate-500"
                  >
                    Open in Notepad
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      const text = staticReport.ai_report_text || "";
                      void openInspectionInEditor(
                        "vscode",
                        staticReport.entry_path,
                        text,
                      )
                        .then((r) =>
                          toast.success(`Opened in VS Code (${r.path})`),
                        )
                        .catch((e) =>
                          toast.error(
                            extractApiError(e, "Could not open VS Code"),
                          ),
                        );
                    }}
                    className="rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-1.5 text-xs font-medium text-slate-200 hover:border-slate-500"
                  >
                    Open in VS Code
                  </button>
                </div>
              )}

              <div className="flex items-center justify-between rounded border border-[#252B37] bg-[#0B0D12] p-2.5">
                <span className="truncate font-mono text-[11px] text-slate-400">
                  SHA-256: {staticReport.sha256}
                </span>
                <button
                  type="button"
                  onClick={() =>
                    copyText(staticReport.sha256, "SHA-256 copied")
                  }
                  className="flex shrink-0 items-center gap-1 rounded border border-[#252B37] px-2 py-0.5 text-[11px] text-slate-300 hover:bg-[#252B37]"
                >
                  <Copy className="h-3 w-3" /> Copy
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
