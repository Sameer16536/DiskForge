import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  extractApiError,
  fetchMaintenanceLogs,
  isAbortError,
  type MaintenanceLogEntry,
} from "@/api/maintenance";
import { RefreshCw, ScrollText } from "lucide-react";
import { toast } from "sonner";

/**
 * MaintenanceLogsTab renders structured entries from logs/maintenance.log
 * so users can inspect backend operations, warnings, and errors in the browser
 * instead of reading raw cmd output.
 */
export function MaintenanceLogsTab() {
  const [entries, setEntries] = useState<MaintenanceLogEntry[]>([]);
  const [logFile, setLogFile] = useState("");
  const [levelFilter, setLevelFilter] = useState("all");
  const [loading, setLoading] = useState(false);
  const abortRef = useRef<AbortController | null>(null);

  const loadLogs = useCallback(async () => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setLoading(true);
    try {
      const res = await fetchMaintenanceLogs(150, controller.signal);
      setEntries(res.entries || []);
      setLogFile(res.log_file || "");
    } catch (err: unknown) {
      if (isAbortError(err)) return;
      toast.error(extractApiError(err, "Failed to load logs"));
    } finally {
      if (abortRef.current === controller) {
        setLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    void loadLogs();
    return () => abortRef.current?.abort();
  }, [loadLogs]);

  const filtered = useMemo(() => {
    if (levelFilter === "all") return entries;
    return entries.filter(
      (e) => (e.level || "info").toLowerCase() === levelFilter,
    );
  }, [entries, levelFilter]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-[#252B37] bg-[#151922] p-4">
        <div className="flex items-center gap-2 text-xs text-slate-400">
          <ScrollText className="h-4 w-4 text-blue-400" />
          <span>
            Log file:{" "}
            <code className="rounded bg-[#0B0D12] px-1.5 py-0.5 text-slate-200">
              {logFile || "logs/maintenance.log"}
            </code>
          </span>
        </div>

        <div className="flex items-center gap-2">
          <select
            aria-label="Filter logs by level"
            value={levelFilter}
            onChange={(e) => setLevelFilter(e.target.value)}
            className="rounded-md border border-[#252B37] bg-[#0B0D12] px-2.5 py-1.5 text-xs text-slate-200 focus:border-blue-500 focus:outline-none"
          >
            <option value="all">All levels</option>
            <option value="info">Info</option>
            <option value="warn">Warn</option>
            <option value="error">Error</option>
          </select>

          <button
            type="button"
            onClick={() => void loadLogs()}
            disabled={loading}
            className="flex items-center gap-1.5 rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:border-slate-600 disabled:opacity-50"
          >
            <RefreshCw
              className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`}
            />
            Refresh
          </button>
        </div>
      </div>

      <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
        {loading && entries.length === 0 ? (
          <div className="space-y-2">
            {[0, 1, 2, 3].map((i) => (
              <div
                key={i}
                className="h-10 animate-pulse rounded-md border border-[#252B37] bg-[#0B0D12]"
              />
            ))}
          </div>
        ) : filtered.length === 0 ? (
          <div className="py-10 text-center text-xs text-slate-500">
            No maintenance log entries match the current filter. Run a scan, analysis, or extraction to populate logs.
          </div>
        ) : (
          <div className="max-h-[34rem] space-y-2 overflow-y-auto pr-1">
            {filtered.map((entry, idx) => {
              const lvl = String(entry.level || "info").toLowerCase();
              const badgeClass =
                lvl === "error" || lvl === "fatal"
                  ? "bg-red-500/15 text-red-300"
                  : lvl === "warn"
                    ? "bg-amber-500/15 text-amber-300"
                    : "bg-blue-500/15 text-blue-300";

              return (
                <div
                  key={`${entry.time || "notime"}-${entry.operation || "op"}-${idx}`}
                  className="rounded-md border border-[#252B37]/80 bg-[#0B0D12] p-3 text-xs"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={`rounded px-1.5 py-0.5 font-mono uppercase ${badgeClass}`}
                    >
                      {lvl}
                    </span>
                    {entry.operation && (
                      <span className="rounded bg-[#151922] px-1.5 py-0.5 font-mono text-slate-300">
                        {String(entry.operation)}
                      </span>
                    )}
                    <span className="font-medium text-slate-100">
                      {String(entry.message || "")}
                    </span>
                    {entry.time && (
                      <span className="ml-auto font-mono text-[11px] text-slate-500">
                        {String(entry.time)}
                      </span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
