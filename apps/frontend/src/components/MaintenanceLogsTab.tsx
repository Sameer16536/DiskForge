import { useEffect, useState } from "react";
import {
  fetchMaintenanceLogs,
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

  async function loadLogs() {
    setLoading(true);
    try {
      const res = await fetchMaintenanceLogs(150);
      setEntries(res.entries || []);
      setLogFile(res.log_file || "");
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to load logs";
      toast.error(msg);
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadLogs();
  }, []);

  const filtered = entries.filter((e) => {
    if (levelFilter === "all") return true;
    return (e.level || "info").toLowerCase() === levelFilter;
  });

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-900/70 p-4">
        <div className="flex items-center gap-2 text-xs text-slate-400">
          <ScrollText className="h-4 w-4 text-cyan-400" />
          <span>
            Log file:{" "}
            <code className="rounded bg-slate-950 px-1.5 py-0.5 text-slate-200">
              {logFile || "logs/maintenance.log"}
            </code>
          </span>
        </div>

        <div className="flex items-center gap-2">
          <select
            value={levelFilter}
            onChange={(e) => setLevelFilter(e.target.value)}
            className="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-slate-200 focus:outline-none"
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
            className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-800 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-700"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
            Refresh
          </button>
        </div>
      </div>

      <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
        {filtered.length === 0 ? (
          <div className="py-10 text-center text-xs text-slate-500">
            No maintenance log entries yet. Run a scan, analysis, or extraction to populate logs.
          </div>
        ) : (
          <div className="max-h-[34rem] space-y-2 overflow-y-auto pr-1">
            {filtered.map((entry, idx) => {
              const lvl = String(entry.level || "info").toLowerCase();
              const badgeClass =
                lvl === "error" || lvl === "fatal"
                  ? "bg-rose-500/15 text-rose-300"
                  : lvl === "warn"
                    ? "bg-amber-500/15 text-amber-300"
                    : "bg-cyan-500/15 text-cyan-300";

              return (
                <div
                  key={`${entry.time || idx}-${idx}`}
                  className="rounded-lg border border-slate-800/80 bg-slate-950/80 p-3 text-xs"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span className={`rounded px-1.5 py-0.5 font-mono uppercase ${badgeClass}`}>
                      {lvl}
                    </span>
                    {entry.operation && (
                      <span className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-slate-300">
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
