import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  analyzeStorage,
  extractApiError,
  isAbortError,
  type DiskVolumeInfo,
  type StorageReport,
} from "@/api/maintenance";
import {
  DetailDrawer,
  type InspectedItem,
} from "@/components/DetailDrawer";
import { formatShortPath } from "@/utils/pathFormat";
import {
  AppWindow,
  ChevronRight,
  File as FileIcon,
  Folder,
  HardDrive,
  Loader2,
  Search,
} from "lucide-react";
import { toast } from "sonner";
import { z } from "zod";

const STORAGE_CACHE_KEY = "diskforge.storage.lastReport";

const storageReportSchema = z
  .object({
    root_path: z.string(),
    scanned_at: z.string(),
    duration_ms: z.number(),
    total_bytes: z.number(),
    total_human: z.string(),
    file_count: z.number(),
    folder_count: z.number(),
    skipped_errors: z.number(),
    top_folders: z.array(
      z.object({
        path: z.string(),
        size_bytes: z.number(),
        size_human: z.string(),
        file_count: z.number(),
      }),
    ),
    top_files: z.array(
      z.object({
        path: z.string(),
        size_bytes: z.number(),
        size_human: z.string(),
        extension: z.string(),
        mod_time: z.string(),
      }),
    ),
    by_extension: z.array(
      z.object({
        extension: z.string(),
        file_count: z.number(),
        total_bytes: z.number(),
        size_human: z.string(),
      }),
    ),
  })
  .passthrough();

function loadCachedReport(): StorageReport | null {
  try {
    const saved = localStorage.getItem(STORAGE_CACHE_KEY);
    if (!saved) return null;
    const parsed = storageReportSchema.safeParse(JSON.parse(saved));
    if (!parsed.success) {
      localStorage.removeItem(STORAGE_CACHE_KEY);
      return null;
    }
    return parsed.data as StorageReport;
  } catch {
    return null;
  }
}

interface StorageAnalyzerTabProps {
  drives?: DiskVolumeInfo[];
  onExtractFolder: (path: string) => void;
  onScanPath: (path: string, kind: "file" | "folder") => void;
}

/**
 * StorageAnalyzerTab visualizes drive capacity, largest folders, largest files,
 * space breakdown by extension, and installed applications using shortened path
 * names and a slide-over DetailDrawer for deep inspection.
 */
export function StorageAnalyzerTab({
  drives = [],
  onExtractFolder,
  onScanPath,
}: StorageAnalyzerTabProps) {
  const [rootPath, setRootPath] = useState("C:\\");
  const [topN, setTopN] = useState(20);
  const [includeApps, setIncludeApps] = useState(true);
  const [loading, setLoading] = useState(false);
  const [report, setReport] = useState<StorageReport | null>(loadCachedReport);
  const [itemFilter, setItemFilter] = useState("");
  const [appSearch, setAppSearch] = useState("");
  const [inspected, setInspected] = useState<InspectedItem | null>(null);
  const analyzeAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    return () => analyzeAbortRef.current?.abort();
  }, []);

  useEffect(() => {
    if (!report) return;
    try {
      localStorage.setItem(STORAGE_CACHE_KEY, JSON.stringify(report));
    } catch {
      // Ignore storage quota errors
    }
  }, [report]);

  const runAnalyze = useCallback(
    async (targetPath: string) => {
      const trimmed = targetPath.trim();
      if (!trimmed) {
        toast.error("Folder or drive path is required");
        return;
      }

      analyzeAbortRef.current?.abort();
      const controller = new AbortController();
      analyzeAbortRef.current = controller;

      setRootPath(trimmed);
      setLoading(true);
      try {
        const res = await analyzeStorage(
          {
            root_path: trimmed,
            top_n: topN,
            include_apps: includeApps,
          },
          controller.signal,
        );
        setReport(res);
        toast.success(
          `Scanned ${res.file_count.toLocaleString()} files in ${(res.duration_ms / 1000).toFixed(1)}s`,
        );
      } catch (err: unknown) {
        if (isAbortError(err)) return;
        toast.error(extractApiError(err, "Failed to analyze storage"));
      } finally {
        if (analyzeAbortRef.current === controller) {
          setLoading(false);
        }
      }
    },
    [topN, includeApps],
  );

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    void runAnalyze(rootPath);
  }

  const maxFolderBytes = report?.top_folders?.[0]?.size_bytes || 1;
  const query = itemFilter.trim().toLowerCase();

  const filteredFolders = useMemo(() => {
    const folders = report?.top_folders || [];
    if (!query) return folders;
    return folders.filter((f) => f.path.toLowerCase().includes(query));
  }, [report?.top_folders, query]);

  const filteredFiles = useMemo(() => {
    const files = report?.top_files || [];
    if (!query) return files;
    return files.filter((f) => f.path.toLowerCase().includes(query));
  }, [report?.top_files, query]);

  const filteredApps = useMemo(() => {
    const apps = report?.installed_apps || [];
    const q = appSearch.trim().toLowerCase();
    if (!q) return apps;
    return apps.filter(
      (app) =>
        app.name.toLowerCase().includes(q) ||
        (app.publisher || "").toLowerCase().includes(q),
    );
  }, [report?.installed_apps, appSearch]);

  return (
    <div className="space-y-6">
      <DetailDrawer
        item={inspected}
        onClose={() => setInspected(null)}
        onAnalyzeFolder={(p) => void runAnalyze(p)}
        onExtractFolder={onExtractFolder}
        onScanPath={onScanPath}
      />

      {/* Scan Controls */}
      <form
        onSubmit={handleSubmit}
        className="rounded-lg border border-[#252B37] bg-[#151922] p-5"
      >
        <div className="grid grid-cols-1 gap-4 md:grid-cols-12 md:items-end">
          <div className="md:col-span-6">
            <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
              <label
                htmlFor="storage-root-path"
                className="text-xs font-medium text-slate-300"
              >
                Folder or drive path
              </label>
              {drives.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {drives.map((d) => (
                    <button
                      key={d.path}
                      type="button"
                      onClick={() => setRootPath(d.path)}
                      className={`rounded border px-2 py-0.5 text-[11px] font-medium transition ${
                        rootPath.toLowerCase() === d.path.toLowerCase()
                          ? "border-blue-500 bg-blue-500/15 text-blue-300"
                          : "border-[#252B37] bg-[#0B0D12] text-slate-400 hover:text-slate-200"
                      }`}
                    >
                      {d.path}
                    </button>
                  ))}
                </div>
              )}
            </div>
            <input
              id="storage-root-path"
              type="text"
              value={rootPath}
              onChange={(e) => setRootPath(e.target.value)}
              placeholder="C:\ or D:\Downloads"
              className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
            />
          </div>

          <div className="md:col-span-2">
            <label
              htmlFor="storage-top-n"
              className="mb-1.5 block text-xs font-medium text-slate-300"
            >
              Result limit
            </label>
            <select
              id="storage-top-n"
              value={topN}
              onChange={(e) => setTopN(Number(e.target.value) || 20)}
              className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 text-sm text-slate-100 focus:border-blue-500 focus:outline-none"
            >
              <option value={20}>Top 20</option>
              <option value={50}>Top 50</option>
              <option value={100}>Top 100</option>
              <option value={250}>Top 250</option>
              <option value={500}>Top 500</option>
            </select>
          </div>

          <div className="flex items-center gap-2 md:col-span-2 md:pb-2">
            <input
              id="include-apps"
              type="checkbox"
              checked={includeApps}
              onChange={(e) => setIncludeApps(e.target.checked)}
              className="h-4 w-4 rounded border-[#252B37] bg-[#0B0D12] text-blue-500"
            />
            <label htmlFor="include-apps" className="text-sm text-slate-300">
              Include apps
            </label>
          </div>

          <div className="md:col-span-2">
            <button
              type="submit"
              disabled={loading}
              className="flex w-full items-center justify-center gap-2 rounded-md bg-blue-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-blue-500 disabled:opacity-50"
            >
              {loading ? (
                <>
                  <Loader2 className="h-4 w-4 animate-spin" />
                  Scanning...
                </>
              ) : (
                <>
                  <HardDrive className="h-4 w-4" />
                  Analyze space
                </>
              )}
            </button>
          </div>
        </div>
      </form>

      {!report && !loading && (
        <div className="rounded-lg border border-dashed border-[#252B37] bg-[#151922]/50 px-6 py-12 text-center">
          <HardDrive className="mx-auto h-8 w-8 text-slate-500" />
          <div className="mt-3 text-sm font-medium text-slate-200">
            Analyze a local drive or folder
          </div>
          <p className="mt-1 text-xs text-slate-400">
            Select a drive pill above or enter any path to inspect largest folders, files, extensions, and installed Windows apps.
          </p>
        </div>
      )}

      {loading && !report && (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <div
              key={i}
              className="h-24 animate-pulse rounded-lg border border-[#252B37] bg-[#151922]"
            />
          ))}
        </div>
      )}

      {report && (
        <>
          {/* Summary Strip */}
          <div className="grid grid-cols-1 gap-4 md:grid-cols-4">
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">Scanned total</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-slate-100">
                {report.total_human}
              </div>
              <div className="mt-1 text-xs tabular-nums text-slate-500">
                {report.file_count.toLocaleString()} files across{" "}
                {report.folder_count.toLocaleString()} folders
              </div>
            </div>

            {report.disk_info && (
              <>
                <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
                  <div className="text-xs text-slate-400">
                    Drive {report.disk_info.path} free
                  </div>
                  <div className="mt-1 text-2xl font-semibold tabular-nums text-emerald-400">
                    {report.disk_info.free_human}
                  </div>
                  <div className="mt-1 text-xs tabular-nums text-slate-500">
                    of {report.disk_info.total_human} capacity
                  </div>
                </div>

                <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4 md:col-span-2">
                  <div className="flex items-center justify-between text-xs text-slate-400">
                    <span>
                      Drive utilization ({report.disk_info.used_human} used)
                    </span>
                    <span className="font-semibold tabular-nums text-slate-200">
                      {report.disk_info.used_percent.toFixed(1)}%
                    </span>
                  </div>
                  <div
                    role="progressbar"
                    aria-label="Drive utilization"
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={Math.round(report.disk_info.used_percent)}
                    className="mt-3 h-2.5 w-full overflow-hidden rounded-full bg-[#0B0D12]"
                  >
                    <div
                      className={`h-full rounded-full transition-all ${
                        report.disk_info.used_percent > 85
                          ? "bg-red-500"
                          : report.disk_info.used_percent > 70
                            ? "bg-amber-500"
                            : "bg-blue-500"
                      }`}
                      style={{
                        width: `${Math.min(100, report.disk_info.used_percent)}%`,
                      }}
                    />
                  </div>
                  <div className="mt-2 text-xs text-slate-500">
                    Completed in {(report.duration_ms / 1000).toFixed(2)}s (
                    {report.skipped_errors} protected paths skipped)
                  </div>
                </div>
              </>
            )}
          </div>

          {/* Extension Breakdown & Filter Bar */}
          <div className="flex flex-col justify-between gap-4 rounded-lg border border-[#252B37] bg-[#151922] p-4 lg:flex-row lg:items-center">
            <div className="flex flex-wrap items-center gap-2">
              <span className="mr-1 text-xs font-medium text-slate-400">
                By type:
              </span>
              {report.by_extension.slice(0, 10).map((ext) => (
                <button
                  key={ext.extension}
                  type="button"
                  onClick={() =>
                    setItemFilter(
                      itemFilter === ext.extension ? "" : ext.extension,
                    )
                  }
                  className={`flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs transition ${
                    itemFilter === ext.extension
                      ? "border-blue-500 bg-blue-500/15 text-blue-200"
                      : "border-[#252B37] bg-[#0B0D12] text-slate-300 hover:border-slate-600"
                  }`}
                >
                  <span className="font-mono font-semibold text-blue-400">
                    {ext.extension}
                  </span>
                  <span className="tabular-nums text-slate-300">
                    {ext.size_human}
                  </span>
                </button>
              ))}
            </div>

            <div className="relative w-full lg:w-64">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-500" />
              <input
                type="text"
                aria-label="Filter folders or files"
                value={itemFilter}
                onChange={(e) => setItemFilter(e.target.value)}
                placeholder="Filter folders or files..."
                className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] py-1.5 pr-3 pl-8 text-xs text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
              />
            </div>
          </div>

          {/* Top Folders & Top Files */}
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-5">
              <div className="mb-3 flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <Folder className="h-4 w-4 text-amber-400" />
                  <h3 className="text-sm font-semibold text-slate-100">
                    Largest folders
                  </h3>
                </div>
                <span className="text-xs text-slate-500">
                  Click any row for details
                </span>
              </div>
              <div className="max-h-[28rem] space-y-2 overflow-y-auto pr-1">
                {filteredFolders.length === 0 ? (
                  <div className="py-10 text-center text-xs text-slate-500">
                    No matching folders.{" "}
                    {itemFilter && (
                      <button
                        type="button"
                        onClick={() => setItemFilter("")}
                        className="text-blue-400 underline hover:text-blue-300"
                      >
                        Clear filter
                      </button>
                    )}
                  </div>
                ) : (
                  filteredFolders.map((folder) => {
                    const pct = Math.max(
                      3,
                      (folder.size_bytes / maxFolderBytes) * 100,
                    );
                    const short = formatShortPath(folder.path, 40);
                    return (
                      <button
                        key={folder.path}
                        type="button"
                        onClick={() =>
                          setInspected({
                            kind: "folder",
                            path: folder.path,
                            sizeBytes: folder.size_bytes,
                            sizeHuman: folder.size_human,
                            fileCount: folder.file_count,
                          })
                        }
                        className="group w-full rounded-md border border-[#252B37]/80 bg-[#0B0D12] px-3 py-2.5 text-left transition hover:border-amber-500/50"
                      >
                        <div className="flex items-center justify-between gap-3">
                          <div className="min-w-0">
                            <div className="truncate text-sm font-medium text-slate-100 group-hover:text-amber-300">
                              {short.name}
                            </div>
                            {short.parent && (
                              <div className="truncate font-mono text-[11px] text-slate-500">
                                {short.parent}
                              </div>
                            )}
                          </div>
                          <div className="flex shrink-0 items-center gap-1.5">
                            <span className="text-xs font-semibold tabular-nums text-amber-300">
                              {folder.size_human}
                            </span>
                            <ChevronRight className="h-3.5 w-3.5 text-slate-600 group-hover:text-slate-300" />
                          </div>
                        </div>
                        <div className="mt-2 h-1 w-full overflow-hidden rounded-full bg-[#151922]">
                          <div
                            className="h-full rounded-full bg-amber-400/80"
                            style={{ width: `${pct}%` }}
                          />
                        </div>
                      </button>
                    );
                  })
                )}
              </div>
            </div>

            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-5">
              <div className="mb-3 flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <FileIcon className="h-4 w-4 text-blue-400" />
                  <h3 className="text-sm font-semibold text-slate-100">
                    Largest files
                  </h3>
                </div>
                <span className="text-xs text-slate-500">
                  Click any row for details
                </span>
              </div>
              <div className="max-h-[28rem] space-y-2 overflow-y-auto pr-1">
                {filteredFiles.length === 0 ? (
                  <div className="py-10 text-center text-xs text-slate-500">
                    No matching files.{" "}
                    {itemFilter && (
                      <button
                        type="button"
                        onClick={() => setItemFilter("")}
                        className="text-blue-400 underline hover:text-blue-300"
                      >
                        Clear filter
                      </button>
                    )}
                  </div>
                ) : (
                  filteredFiles.map((file) => {
                    const short = formatShortPath(file.path, 42);
                    return (
                      <button
                        key={file.path}
                        type="button"
                        onClick={() =>
                          setInspected({
                            kind: "file",
                            path: file.path,
                            sizeBytes: file.size_bytes,
                            sizeHuman: file.size_human,
                            extension: file.extension,
                            modTime: file.mod_time,
                          })
                        }
                        className="group flex w-full items-center justify-between gap-3 rounded-md border border-[#252B37]/80 bg-[#0B0D12] px-3 py-2.5 text-left transition hover:border-blue-500/50"
                      >
                        <div className="min-w-0">
                          <div className="truncate text-sm font-medium text-slate-100 group-hover:text-blue-300">
                            {short.name}
                          </div>
                          <div className="mt-0.5 truncate font-mono text-[11px] text-slate-500">
                            {short.parent}
                          </div>
                        </div>
                        <div className="flex shrink-0 items-center gap-2">
                          <div className="text-right">
                            <div className="text-xs font-semibold tabular-nums text-blue-300">
                              {file.size_human}
                            </div>
                            <div className="text-[11px] text-slate-500">
                              {new Date(file.mod_time).toLocaleDateString()}
                            </div>
                          </div>
                          <ChevronRight className="h-3.5 w-3.5 text-slate-600 group-hover:text-slate-300" />
                        </div>
                      </button>
                    );
                  })
                )}
              </div>
            </div>
          </div>

          {/* Installed Applications */}
          {report.installed_apps && report.installed_apps.length > 0 && (
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-5">
              <div className="mb-4 flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
                <div className="flex items-center gap-2">
                  <AppWindow className="h-4 w-4 text-violet-400" />
                  <h3 className="text-sm font-semibold text-slate-100">
                    Installed applications ({filteredApps.length})
                  </h3>
                </div>
                <div className="relative w-full sm:w-64">
                  <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-500" />
                  <input
                    type="text"
                    aria-label="Filter apps or publishers"
                    value={appSearch}
                    onChange={(e) => setAppSearch(e.target.value)}
                    placeholder="Filter apps or publishers..."
                    className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] py-1.5 pr-3 pl-8 text-xs text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
                  />
                </div>
              </div>

              <div className="overflow-x-auto">
                <table className="w-full min-w-[640px] text-left text-xs">
                  <thead>
                    <tr className="border-b border-[#252B37] text-slate-400">
                      <th className="pb-2 font-medium">Application</th>
                      <th className="pb-2 font-medium">Version</th>
                      <th className="pb-2 font-medium">Publisher</th>
                      <th className="pb-2 font-medium">Install folder</th>
                      <th className="pb-2 text-right font-medium">Size</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#252B37]/60">
                    {filteredApps.length === 0 ? (
                      <tr>
                        <td
                          colSpan={5}
                          className="py-8 text-center text-xs text-slate-500"
                        >
                          No matching applications.
                        </td>
                      </tr>
                    ) : (
                      filteredApps.map((app, idx) => (
                        <tr
                          key={`${app.name}-${app.version || "na"}-${app.install_location || idx}`}
                          className="hover:bg-[#0B0D12]/60"
                        >
                          <td className="py-2 pr-3 font-medium text-slate-200">
                            {app.name}
                          </td>
                          <td className="py-2 pr-3 tabular-nums text-slate-400">
                            {app.version || "-"}
                          </td>
                          <td className="py-2 pr-3 text-slate-400">
                            {app.publisher || "-"}
                          </td>
                          <td
                            className="max-w-xs truncate py-2 pr-3 font-mono text-slate-500"
                            title={app.install_location}
                          >
                            {app.install_location
                              ? formatShortPath(app.install_location, 32).name
                              : "-"}
                          </td>
                          <td className="py-2 text-right font-semibold tabular-nums text-violet-300">
                            {app.size_bytes > 0 ? app.size_human : "Unknown"}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}
