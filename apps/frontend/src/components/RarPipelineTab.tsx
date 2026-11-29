import { useEffect, useState } from "react";
import {
  formatBytes,
  runRarPipeline,
  trustHash,
  type ExtractReport,
} from "@/api/maintenance";
import {
  Archive,
  CheckCircle2,
  Loader2,
  ShieldAlert,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";

interface RarPipelineTabProps {
  prefillSourceDir?: string;
}

/**
 * RarPipelineTab provides a UI for sequential low-storage .rar extraction:
 * scan each archive -> extract -> verify -> delete .rar -> optionally combine into one file.
 */
export function RarPipelineTab({ prefillSourceDir }: RarPipelineTabProps) {
  const [sourceDir, setSourceDir] = useState("");
  const [outputDir, setOutputDir] = useState("");
  const [combineFile, setCombineFile] = useState("");
  const [password, setPassword] = useState("");
  const [deleteAfter, setDeleteAfter] = useState(true);
  const [scanBefore, setScanBefore] = useState(true);
  const [dryRun, setDryRun] = useState(true);
  const [loading, setLoading] = useState(false);
  const [report, setReport] = useState<ExtractReport | null>(null);

  useEffect(() => {
    if (prefillSourceDir) {
      setSourceDir(prefillSourceDir);
    }
  }, [prefillSourceDir]);

  async function handleRun(e: React.FormEvent) {
    e.preventDefault();
    if (!sourceDir.trim() || !outputDir.trim()) {
      toast.error("Source and Output directories are required");
      return;
    }

    setLoading(true);
    try {
      const res = await runRarPipeline({
        source_dir: sourceDir.trim(),
        output_dir: outputDir.trim(),
        combine_file_path: combineFile.trim() || undefined,
        delete_after_extract: deleteAfter,
        scan_before_extract: scanBefore,
        dry_run: dryRun,
        password: password || undefined,
      });
      setReport(res);
      toast.success(
        dryRun
          ? `Dry run complete: ${res.total_groups} RAR group(s) found`
          : `Processed ${res.extracted_groups}/${res.total_groups} RAR group(s), freed ${res.total_freed_human}`,
      );
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "RAR pipeline failed";
      toast.error(msg);
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="space-y-6">
      <form
        onSubmit={handleRun}
        className="space-y-4 rounded-xl border border-slate-800 bg-slate-900/70 p-5"
      >
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-400">
              Source Folder (containing .rar files)
            </label>
            <input
              type="text"
              value={sourceDir}
              onChange={(e) => setSourceDir(e.target.value)}
              placeholder="D:\Downloads\Rars"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-cyan-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-400">
              Output Folder (extracted destination)
            </label>
            <input
              type="text"
              value={outputDir}
              onChange={(e) => setOutputDir(e.target.value)}
              placeholder="D:\Extracted"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-cyan-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-400">
              Combined Output File (optional)
            </label>
            <input
              type="text"
              value={combineFile}
              onChange={(e) => setCombineFile(e.target.value)}
              placeholder="D:\Combined\merged.bin (optional)"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-cyan-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-400">
              Archive Password (optional)
            </label>
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="Leave blank if unencrypted"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-cyan-500 focus:outline-none"
            />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-4 border-t border-slate-800 pt-4">
          <div className="flex flex-wrap gap-5 text-sm text-slate-300">
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={scanBefore}
                onChange={(e) => setScanBefore(e.target.checked)}
                className="h-4 w-4 rounded border-slate-700 bg-slate-950 text-cyan-500"
              />
              Scan for viruses before extract
            </label>

            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={deleteAfter}
                onChange={(e) => setDeleteAfter(e.target.checked)}
                className="h-4 w-4 rounded border-slate-700 bg-slate-950 text-rose-500"
              />
              Delete .rar after verified extract
            </label>

            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={dryRun}
                onChange={(e) => setDryRun(e.target.checked)}
                className="h-4 w-4 rounded border-slate-700 bg-slate-950 text-amber-500"
              />
              Dry Run (preview only)
            </label>
          </div>

          <button
            type="submit"
            disabled={loading}
            className="flex items-center gap-2 rounded-lg bg-cyan-500 px-5 py-2 text-sm font-semibold text-slate-950 transition hover:bg-cyan-400 disabled:opacity-50"
          >
            {loading ? (
              <>
                <Loader2 className="h-4 w-4 animate-spin" />
                Processing...
              </>
            ) : (
              <>
                <Archive className="h-4 w-4" />
                {dryRun ? "Preview Pipeline" : "Extract & Reclaim Space"}
              </>
            )}
          </button>
        </div>
      </form>

      {report && (
        <>
          <div className="grid grid-cols-2 gap-4 md:grid-cols-5">
            <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
              <div className="text-xs text-slate-400">RAR Groups</div>
              <div className="mt-1 text-2xl font-bold text-slate-100">
                {report.total_groups}
              </div>
            </div>
            <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
              <div className="text-xs text-slate-400">Extracted</div>
              <div className="mt-1 text-2xl font-bold text-cyan-400">
                {report.extracted_groups}
              </div>
            </div>
            <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
              <div className="text-xs text-slate-400">Deleted</div>
              <div className="mt-1 text-2xl font-bold text-emerald-400">
                {report.deleted_groups}
              </div>
            </div>
            <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
              <div className="text-xs text-slate-400">Skipped</div>
              <div className="mt-1 text-2xl font-bold text-amber-400">
                {report.skipped_groups}
              </div>
            </div>
            <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
              <div className="text-xs text-slate-400">Space Reclaimed</div>
              <div className="mt-1 text-2xl font-bold text-emerald-400">
                {report.total_freed_human}
              </div>
            </div>
          </div>

          <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-5">
            <div className="mb-3 flex items-center justify-between text-xs text-slate-400">
              <span>Extractor: {report.extractor_tool}</span>
              {report.combine_file_path && report.combine_file_bytes ? (
                <span className="text-cyan-300">
                  Combined File: {report.combine_file_path} (
                  {formatBytes(report.combine_file_bytes)})
                </span>
              ) : null}
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-800 text-slate-400">
                    <th className="pb-2 font-medium">Archive Group</th>
                    <th className="pb-2 font-medium">Volumes</th>
                    <th className="pb-2 font-medium">Virus Scan</th>
                    <th className="pb-2 font-medium">Extracted</th>
                    <th className="pb-2 font-medium">Deleted</th>
                    <th className="pb-2 text-right font-medium">Freed</th>
                    <th className="pb-2 text-right font-medium">Notes</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/60">
                  {report.results.map((item) => (
                    <tr key={item.entry_archive} className="hover:bg-slate-800/30">
                      <td className="py-2.5 pr-3 font-mono text-slate-200">
                        {item.group_name}
                      </td>
                      <td className="py-2.5 pr-3 text-slate-400">
                        {item.volumes.length} ({formatBytes(item.archive_bytes)})
                      </td>
                      <td className="py-2.5 pr-3">
                        {item.scan_status ? (
                          <span
                            className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-medium ${
                              item.scan_status === "clean"
                                ? "bg-emerald-500/15 text-emerald-300"
                                : "bg-rose-500/15 text-rose-300"
                            }`}
                          >
                            {item.scan_status === "clean" ? (
                              <CheckCircle2 className="h-3 w-3" />
                            ) : (
                              <ShieldAlert className="h-3 w-3" />
                            )}
                            {item.scan_status}
                          </span>
                        ) : (
                          <span className="text-slate-500">skipped</span>
                        )}
                      </td>
                      <td className="py-2.5 pr-3 text-slate-300">
                        {item.extracted ? "Yes" : "No"}
                      </td>
                      <td className="py-2.5 pr-3">
                        {item.deleted ? (
                          <span className="inline-flex items-center gap-1 text-emerald-400">
                            <Trash2 className="h-3 w-3" /> Deleted
                          </span>
                        ) : (
                          <span className="text-slate-500">Kept</span>
                        )}
                      </td>
                      <td className="py-2.5 pr-3 text-right font-semibold text-emerald-300">
                        {item.freed_bytes > 0 ? formatBytes(item.freed_bytes) : "-"}
                      </td>
                      <td className="py-2.5 text-right text-slate-400">
                        <div className="flex items-center justify-end gap-2">
                          <span>
                            {item.error || item.skipped_reason || `${item.duration_ms}ms`}
                          </span>
                          {item.scan_status === "infected" && item.scan_sha256 && (
                            <button
                              type="button"
                              onClick={() => {
                                void trustHash(
                                  item.scan_sha256!,
                                  `False positive override for ${item.group_name}`,
                                ).then(() =>
                                  toast.success(
                                    "SHA-256 added to false-positive allowlist. Re-run pipeline to extract.",
                                  ),
                                );
                              }}
                              className="rounded bg-amber-500/20 px-2 py-0.5 text-[11px] font-semibold text-amber-300 hover:bg-amber-500/30"
                            >
                              Trust (False Positive)
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}
    </div>
  );
}
