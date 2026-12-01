import { useEffect, useRef, useState } from "react";
import {
  deleteJunk,
  extractApiError,
  isAbortError,
  scanJunk,
  type DeleteJunkReport,
  type JunkScanReport,
} from "@/api/maintenance";
import {
  CheckSquare,
  Loader2,
  Sparkles,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";

/**
 * JunkCleanerTab discovers temporary, cache, crash-dump, and stale files,
 * and provides both a One-Click Safe Auto-Clean and manual selective deletion.
 */
export function JunkCleanerTab() {
  const [extraPath, setExtraPath] = useState("");
  const [scanning, setScanning] = useState(false);
  const [cleaning, setCleaning] = useState(false);
  const [report, setReport] = useState<JunkScanReport | null>(null);
  const [selectedPaths, setSelectedPaths] = useState<Record<string, boolean>>(
    {},
  );
  const [lastDelete, setLastDelete] = useState<DeleteJunkReport | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    return () => abortRef.current?.abort();
  }, []);

  async function handleScan(e?: React.FormEvent) {
    if (e) e.preventDefault();
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setScanning(true);
    try {
      const res = await scanJunk(extraPath.trim() || undefined, controller.signal);
      setReport(res);
      const initial: Record<string, boolean> = {};
      for (const s of res.suggestions) {
        if (s.safety_level === "safe") {
          initial[s.path] = true;
        }
      }
      setSelectedPaths(initial);
      toast.success(
        `Found ${res.total_human} of cleanable junk (${res.safe_human} safe)`,
      );
    } catch (err: unknown) {
      if (isAbortError(err)) return;
      toast.error(extractApiError(err, "Junk scan failed"));
    } finally {
      if (abortRef.current === controller) {
        setScanning(false);
      }
    }
  }

  async function handleAutoCleanSafe() {
    if (!report || report.safe_bytes === 0) return;
    const confirmed = window.confirm(
      `Permanently clean all SAFE temporary/cache folders (${report.safe_human})? Locked or in-use files will be skipped automatically.`,
    );
    if (!confirmed) return;

    setCleaning(true);
    try {
      const res = await deleteJunk({ auto_safe_only: true });
      setLastDelete(res);
      toast.success(
        `Auto-cleaned ${res.total_freed_human} (${res.deleted_files} files)`,
      );
      await handleScan();
    } catch (err: unknown) {
      if (isAbortError(err)) return;
      toast.error(extractApiError(err, "Auto-clean failed"));
    } finally {
      setCleaning(false);
    }
  }

  async function handleManualDelete() {
    const paths = Object.entries(selectedPaths)
      .filter(([, checked]) => checked)
      .map(([p]) => p);
    if (paths.length === 0) {
      toast.error("Select at least one item to delete");
      return;
    }

    const hasCaution = report?.suggestions.some(
      (s) => paths.includes(s.path) && s.safety_level === "caution",
    );
    const confirmed = window.confirm(
      `Permanently delete contents of ${paths.length} selected item(s)?${
        hasCaution ? " Warning: selection includes CAUTION items." : ""
      }`,
    );
    if (!confirmed) return;

    setCleaning(true);
    try {
      const res = await deleteJunk({ paths, auto_safe_only: false });
      setLastDelete(res);
      toast.success(
        `Deleted ${res.total_freed_human} (${res.deleted_files} files)`,
      );
      await handleScan();
    } catch (err: unknown) {
      if (isAbortError(err)) return;
      toast.error(extractApiError(err, "Manual delete failed"));
    } finally {
      setCleaning(false);
    }
  }

  function togglePath(path: string) {
    setSelectedPaths((prev) => ({ ...prev, [path]: !prev[path] }));
  }

  return (
    <div className="space-y-6">
      <form
        onSubmit={handleScan}
        className="rounded-lg border border-[#252B37] bg-[#151922] p-5"
      >
        <div className="grid grid-cols-1 gap-4 md:grid-cols-12 md:items-end">
          <div className="md:col-span-8">
            <label
              htmlFor="junk-extra-path"
              className="mb-1.5 block text-xs font-medium text-slate-300"
            >
              Optional extra folder to scan for stale .tmp / .bak / .old / .dmp files (&gt;7 days)
            </label>
            <input
              id="junk-extra-path"
              type="text"
              value={extraPath}
              onChange={(e) => setExtraPath(e.target.value)}
              placeholder="e.g. C:\Users\You\Downloads (optional)"
              className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
            />
          </div>

          <div className="md:col-span-4">
            <button
              type="submit"
              disabled={scanning || cleaning}
              className="flex w-full items-center justify-center gap-2 rounded-md bg-blue-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-blue-500 disabled:opacity-50"
            >
              {scanning ? (
                <>
                  <Loader2 className="h-4 w-4 animate-spin" />
                  Scanning Junk...
                </>
              ) : (
                <>
                  <Sparkles className="h-4 w-4" />
                  Scan for Junk &amp; Temp Files
                </>
              )}
            </button>
          </div>
        </div>
      </form>

      {!report && !scanning && (
        <div className="rounded-lg border border-dashed border-[#252B37] bg-[#151922]/50 px-6 py-12 text-center">
          <Sparkles className="mx-auto h-8 w-8 text-slate-500" />
          <div className="mt-3 text-sm font-medium text-slate-200">
            Ready to scan Windows temporary &amp; cache folders
          </div>
          <p className="mt-1 text-xs text-slate-400">
            Click &ldquo;Scan for Junk &amp; Temp Files&rdquo; to preview reclaimable space before deleting anything.
          </p>
        </div>
      )}

      {report && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-4 rounded-lg border border-[#252B37] bg-[#151922] p-5">
            <div className="flex flex-wrap gap-6">
              <div>
                <div className="text-xs text-slate-400">Total Reclaimable</div>
                <div className="text-2xl font-semibold tabular-nums text-amber-300">
                  {report.total_human}
                </div>
              </div>
              <div>
                <div className="text-xs text-slate-400">Safe Auto-Cleanable</div>
                <div className="text-2xl font-semibold tabular-nums text-emerald-400">
                  {report.safe_human}
                </div>
              </div>
            </div>

            <div className="flex flex-wrap gap-3">
              <button
                type="button"
                onClick={() => void handleManualDelete()}
                disabled={cleaning || scanning}
                className="flex items-center gap-2 rounded-md border border-red-500/40 bg-red-500/15 px-4 py-2 text-sm font-medium text-red-200 transition hover:bg-red-500/25 disabled:opacity-50"
              >
                <CheckSquare className="h-4 w-4" />
                Delete Selected
              </button>

              <button
                type="button"
                onClick={() => void handleAutoCleanSafe()}
                disabled={cleaning || scanning || report.safe_bytes === 0}
                className="flex items-center gap-2 rounded-md bg-emerald-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-emerald-500 disabled:opacity-50"
              >
                {cleaning ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Trash2 className="h-4 w-4" />
                )}
                One-Click Auto-Clean Safe ({report.safe_human})
              </button>
            </div>
          </div>

          <div className="rounded-lg border border-[#252B37] bg-[#151922] p-5">
            <div className="space-y-2.5">
              {report.suggestions.map((item) => {
                const checked = !!selectedPaths[item.path];
                return (
                  <label
                    key={item.path}
                    className="flex cursor-pointer items-start justify-between gap-4 rounded-md border border-[#252B37] bg-[#0B0D12] p-3.5 transition hover:border-slate-600"
                  >
                    <div className="flex items-start gap-3">
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => togglePath(item.path)}
                        className="mt-1 h-4 w-4 rounded border-[#252B37] bg-[#151922] text-blue-500"
                      />
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="text-sm font-medium text-slate-100">
                            {item.category}
                          </span>
                          <span
                            className={`rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase ${
                              item.safety_level === "safe"
                                ? "bg-emerald-500/15 text-emerald-300"
                                : "bg-amber-500/15 text-amber-300"
                            }`}
                          >
                            {item.safety_level}
                          </span>
                        </div>
                        <div className="mt-0.5 font-mono text-xs text-slate-400">
                          {item.path}
                        </div>
                        <div className="mt-1 text-xs text-slate-500">
                          {item.description} · {item.file_count.toLocaleString()}{" "}
                          file(s)
                        </div>
                      </div>
                    </div>
                    <div className="shrink-0 text-sm font-semibold tabular-nums text-blue-300">
                      {item.size_human}
                    </div>
                  </label>
                );
              })}
              {report.suggestions.length === 0 && (
                <div className="py-8 text-center text-xs text-slate-500">
                  No junk files found! Your temp/cache folders are already clean.
                </div>
              )}
            </div>
          </div>
        </>
      )}

      {lastDelete && (
        <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-4 text-xs text-emerald-200">
          Last cleanup freed <strong>{lastDelete.total_freed_human}</strong>{" "}
          across {lastDelete.deleted_files.toLocaleString()} deleted file(s) (
          {lastDelete.skipped_files.toLocaleString()} in-use/locked file(s)
          safely skipped).
        </div>
      )}
    </div>
  );
}
