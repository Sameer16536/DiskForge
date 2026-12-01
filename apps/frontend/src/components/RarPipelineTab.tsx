import { useEffect, useMemo, useRef, useState } from "react";
import type { PrefillTarget } from "@/App";
import {
  discoverRarArchives,
  extractApiError,
  formatBytes,
  isAbortError,
  runRarPipeline,
  trustHash,
  type ExtractReport,
  type RarGroup,
} from "@/api/maintenance";
import {
  AlertTriangle,
  Archive,
  CheckCircle2,
  FolderSearch,
  ListChecks,
  Loader2,
  ShieldAlert,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";

interface RarPipelineTabProps {
  prefillTarget?: PrefillTarget | null;
}

type InputMode = "folder" | "files";

/**
 * RarPipelineTab provides a UI for multi-archive low-storage .rar extraction:
 * discover or specify multiple .rar archives -> optionally scan -> extract into isolated
 * staging -> verify -> delete .rar sources -> sync into output_dir or one combined file.
 */
export function RarPipelineTab({ prefillTarget }: RarPipelineTabProps) {
  const [inputMode, setInputMode] = useState<InputMode>("folder");
  const [sourceDir, setSourceDir] = useState("");
  const [multiFilesText, setMultiFilesText] = useState("");
  const [outputDir, setOutputDir] = useState("");
  const [combineFile, setCombineFile] = useState("");
  const [password, setPassword] = useState("");
  const [deleteAfter, setDeleteAfter] = useState(true);
  const [rollingDelete, setRollingDelete] = useState(true);
  const [scanBefore, setScanBefore] = useState(true);
  const [dryRun, setDryRun] = useState(true);

  const [discovering, setDiscovering] = useState(false);
  const [discoveredGroups, setDiscoveredGroups] = useState<RarGroup[] | null>(
    null,
  );
  const [selectedGroups, setSelectedGroups] = useState<Record<string, boolean>>(
    {},
  );

  const [loading, setLoading] = useState(false);
  const [report, setReport] = useState<ExtractReport | null>(null);
  const [trustingHash, setTrustingHash] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    return () => abortRef.current?.abort();
  }, []);

  useEffect(() => {
    if (prefillTarget?.path) {
      setInputMode("folder");
      setSourceDir(prefillTarget.path);
      setDiscoveredGroups(null);
    }
  }, [prefillTarget]);

  const parsedMultiFiles = useMemo(
    () =>
      multiFilesText
        .split(/\r?\n/)
        .map((s) => s.trim().replace(/^"(.*)"$/, "$1"))
        .filter(Boolean),
    [multiFilesText],
  );

  const selectedCount = useMemo(() => {
    if (!discoveredGroups) return 0;
    return discoveredGroups.filter((g) => selectedGroups[g.entry_archive])
      .length;
  }, [discoveredGroups, selectedGroups]);

  async function handleDiscover() {
    const payload =
      inputMode === "folder"
        ? { source_dir: sourceDir.trim() }
        : { source_files: parsedMultiFiles };

    if (inputMode === "folder" && !sourceDir.trim()) {
      toast.error("Source Folder is required to discover archives");
      return;
    }
    if (inputMode === "files" && parsedMultiFiles.length === 0) {
      toast.error("Paste at least one .rar file path");
      return;
    }

    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setDiscovering(true);
    try {
      const res = await discoverRarArchives(payload, controller.signal);
      setDiscoveredGroups(res.groups);
      const initial: Record<string, boolean> = {};
      for (const g of res.groups) {
        initial[g.entry_archive] = true;
      }
      setSelectedGroups(initial);
      if (res.total_groups === 0) {
        toast.info("No .rar archives found");
      } else {
        toast.success(
          `Discovered ${res.total_groups} archive group(s) (${res.total_human})`,
        );
      }
    } catch (err: unknown) {
      if (isAbortError(err)) return;
      toast.error(extractApiError(err, "Failed to discover .rar archives"));
    } finally {
      if (abortRef.current === controller) {
        setDiscovering(false);
      }
    }
  }

  function toggleAllGroups(checked: boolean) {
    if (!discoveredGroups) return;
    const next: Record<string, boolean> = {};
    for (const g of discoveredGroups) {
      next[g.entry_archive] = checked;
    }
    setSelectedGroups(next);
  }

  async function handleRun(e: React.FormEvent) {
    e.preventDefault();
    if (!outputDir.trim()) {
      toast.error("Output Folder is required");
      return;
    }

    let sourceFilesPayload: string[] | undefined;
    let sourceDirPayload: string | undefined;

    if (discoveredGroups !== null) {
      const chosen = discoveredGroups.filter(
        (g) => selectedGroups[g.entry_archive],
      );
      if (chosen.length === 0) {
        toast.error("Select at least one discovered .rar group to process");
        return;
      }
      sourceFilesPayload = chosen.flatMap((g) => g.all_volumes);
      if (inputMode === "folder" && sourceDir.trim()) {
        sourceDirPayload = sourceDir.trim();
      }
    } else if (inputMode === "files") {
      if (parsedMultiFiles.length === 0) {
        toast.error("Provide at least one .rar file path");
        return;
      }
      sourceFilesPayload = parsedMultiFiles;
    } else {
      if (!sourceDir.trim()) {
        toast.error("Source Folder is required");
        return;
      }
      sourceDirPayload = sourceDir.trim();
    }

    if (!dryRun && deleteAfter) {
      const targetSummary = sourceFilesPayload
        ? `${selectedCount || sourceFilesPayload.length} selected archive item(s)`
        : `all .rar archives in "${sourceDirPayload}"`;
      const confirmed = window.confirm(
        `Extract ${targetSummary} and PERMANENTLY DELETE the source .rar volume(s) after verified extraction?`,
      );
      if (!confirmed) return;
    }

    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setLoading(true);
    try {
      const res = await runRarPipeline(
        {
          source_dir: sourceDirPayload,
          source_files: sourceFilesPayload,
          output_dir: outputDir.trim(),
          combine_file_path: combineFile.trim() || undefined,
          delete_after_extract: deleteAfter,
          rolling_volume_delete: deleteAfter && rollingDelete,
          scan_before_extract: scanBefore,
          dry_run: dryRun,
          password: password || undefined,
        },
        controller.signal,
      );
      setReport(res);
      toast.success(
        dryRun
          ? `Dry run complete: ${res.total_groups} RAR group(s) found`
          : `Processed ${res.extracted_groups}/${res.total_groups} RAR group(s), freed ${res.total_freed_human}`,
      );
    } catch (err: unknown) {
      if (isAbortError(err)) return;
      toast.error(extractApiError(err, "RAR pipeline failed"));
    } finally {
      if (abortRef.current === controller) {
        setLoading(false);
      }
    }
  }

  async function handleTrustFalsePositive(sha256: string, groupName: string) {
    const confirmed = window.confirm(
      `Trust SHA-256 ${sha256.slice(0, 12)}... for "${groupName}" as a false positive? This bypasses antivirus blocks for this exact archive hash.`,
    );
    if (!confirmed) return;

    setTrustingHash(sha256);
    try {
      await trustHash(sha256, `False positive override for ${groupName}`);
      toast.success(
        "SHA-256 added to false-positive allowlist. Re-run pipeline to extract.",
      );
    } catch (err: unknown) {
      toast.error(extractApiError(err, "Failed to trust SHA-256 hash"));
    } finally {
      setTrustingHash(null);
    }
  }

  return (
    <div className="space-y-6">
      <form
        onSubmit={handleRun}
        className="space-y-4 rounded-lg border border-[#252B37] bg-[#151922] p-5"
      >
        {/* Input Mode Switcher */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#252B37] pb-3">
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setInputMode("folder");
                setDiscoveredGroups(null);
              }}
              className={`rounded-md border px-3 py-1.5 text-xs font-medium transition ${inputMode === "folder"
                ? "border-blue-500 bg-blue-500/15 text-blue-300"
                : "border-[#252B37] bg-[#0B0D12] text-slate-400 hover:text-slate-200"
                }`}
            >
              Folder (Select Multiple)
            </button>
            <button
              type="button"
              onClick={() => {
                setInputMode("files");
                setDiscoveredGroups(null);
              }}
              className={`rounded-md border px-3 py-1.5 text-xs font-medium transition ${inputMode === "files"
                ? "border-blue-500 bg-blue-500/15 text-blue-300"
                : "border-[#252B37] bg-[#0B0D12] text-slate-400 hover:text-slate-200"
                }`}
            >
              Multiple .rar File Paths
            </button>
          </div>

          <button
            type="button"
            onClick={() => void handleDiscover()}
            disabled={discovering || loading}
            className="flex items-center gap-1.5 rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:border-blue-500/60 hover:text-blue-300 disabled:opacity-50"
          >
            {discovering ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <FolderSearch className="h-3.5 w-3.5 text-blue-400" />
            )}
            Discover &amp; Select Archives
          </button>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {inputMode === "folder" ? (
            <div>
              <label
                htmlFor="rar-source-dir"
                className="mb-1.5 block text-xs font-medium text-slate-300"
              >
                Source folder (containing .rar files)
              </label>
              <input
                id="rar-source-dir"
                type="text"
                value={sourceDir}
                onChange={(e) => {
                  setSourceDir(e.target.value);
                  setDiscoveredGroups(null);
                }}
                placeholder="D:\Downloads\Rars"
                className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
              />
            </div>
          ) : (
            <div>
              <label
                htmlFor="rar-multi-files"
                className="mb-1.5 block text-xs font-medium text-slate-300"
              >
                Multiple .rar file paths (one path per line)
              </label>
              <textarea
                id="rar-multi-files"
                rows={3}
                value={multiFilesText}
                onChange={(e) => {
                  setMultiFilesText(e.target.value);
                  setDiscoveredGroups(null);
                }}
                placeholder={"D:\\Downloads\\part1.rar\nD:\\Downloads\\part2.rar\nE:\\Backups\\extra.rar"}
                className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 font-mono text-xs text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
              />
            </div>
          )}

          <div>
            <label
              htmlFor="rar-output-dir"
              className="mb-1.5 block text-xs font-medium text-slate-300"
            >
              Output folder (extracted destination)
            </label>
            <input
              id="rar-output-dir"
              type="text"
              value={outputDir}
              onChange={(e) => setOutputDir(e.target.value)}
              placeholder="D:\Extracted"
              className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
            />
          </div>

          <div>
            <label
              htmlFor="rar-combine-file"
              className="mb-1.5 block text-xs font-medium text-slate-300"
            >
              Combined output file (optional — syncs extracted files into one)
            </label>
            <input
              id="rar-combine-file"
              type="text"
              value={combineFile}
              onChange={(e) => setCombineFile(e.target.value)}
              placeholder="D:\Combined\merged.bin (optional)"
              className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
            />
          </div>

          <div>
            <label
              htmlFor="rar-password"
              className="mb-1.5 block text-xs font-medium text-slate-300"
            >
              Archive password (optional)
            </label>
            <input
              id="rar-password"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="Leave blank if unencrypted"
              className="w-full rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-blue-500 focus:outline-none"
            />
          </div>
        </div>

        {/* Discovered Archive Selection List */}
        {discoveredGroups && (
          <div className="rounded-md border border-[#252B37] bg-[#0B0D12] p-4">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-xs font-semibold text-slate-200">
                <ListChecks className="h-4 w-4 text-blue-400" />
                <span>
                  Selected {selectedCount} of {discoveredGroups.length}{" "}
                  discovered archive group(s)
                </span>
              </div>
              {discoveredGroups.length > 0 && (
                <div className="flex gap-2 text-xs">
                  <button
                    type="button"
                    onClick={() => toggleAllGroups(true)}
                    className="text-blue-400 hover:text-blue-300"
                  >
                    Select all
                  </button>
                  <span className="text-slate-600">·</span>
                  <button
                    type="button"
                    onClick={() => toggleAllGroups(false)}
                    className="text-slate-400 hover:text-slate-200"
                  >
                    Clear
                  </button>
                </div>
              )}
            </div>

            {discoveredGroups.length === 0 ? (
              <div className="py-4 text-center text-xs text-slate-500">
                No .rar archives found at the specified location.
              </div>
            ) : (
              <div className="max-h-56 space-y-1.5 overflow-y-auto pr-1">
                {discoveredGroups.map((g) => {
                  const checked = !!selectedGroups[g.entry_archive];
                  return (
                    <label
                      key={g.entry_archive}
                      className="flex cursor-pointer items-center justify-between gap-3 rounded border border-[#252B37] bg-[#151922] px-3 py-2 text-xs transition hover:border-slate-600"
                    >
                      <div className="flex min-w-0 items-center gap-2.5">
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() =>
                            setSelectedGroups((prev) => ({
                              ...prev,
                              [g.entry_archive]: !prev[g.entry_archive],
                            }))
                          }
                          className="h-4 w-4 rounded border-[#252B37] bg-[#0B0D12] text-blue-500"
                        />
                        <div className="min-w-0">
                          <div className="truncate font-mono font-medium text-slate-200">
                            {g.group_name}
                          </div>
                          <div className="truncate font-mono text-[11px] text-slate-500">
                            {g.entry_archive}
                          </div>
                          {g.warning && (
                            <div className="mt-0.5 flex items-center gap-1 text-[11px] text-amber-300">
                              <AlertTriangle className="h-3 w-3" />
                              {g.warning}
                            </div>
                          )}
                        </div>
                      </div>
                      <div className="shrink-0 text-right">
                        <div className="font-semibold tabular-nums text-blue-300">
                          {g.total_human}
                        </div>
                        <div className="text-[11px] text-slate-500">
                          {g.all_volumes.length} vol(s)
                        </div>
                      </div>
                    </label>
                  );
                })}
              </div>
            )}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-4 border-t border-[#252B37] pt-4">
          <div className="flex flex-wrap gap-5 text-sm text-slate-300">
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={scanBefore}
                onChange={(e) => setScanBefore(e.target.checked)}
                className="h-4 w-4 rounded border-[#252B37] bg-[#0B0D12] text-blue-500"
              />
              Scan for viruses before extract
            </label>

            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={deleteAfter}
                onChange={(e) => setDeleteAfter(e.target.checked)}
                className="h-4 w-4 rounded border-[#252B37] bg-[#0B0D12] text-red-500"
              />
              Delete .rar after verified extract
            </label>

            {deleteAfter && (
              <label
                className="flex items-center gap-2"
                title="Deletes each completed .partN.rar volume immediately as UnRAR moves to the next part, keeping peak free space near 1 volume size"
              >
                <input
                  type="checkbox"
                  checked={rollingDelete}
                  onChange={(e) => setRollingDelete(e.target.checked)}
                  className="h-4 w-4 rounded border-[#252B37] bg-[#0B0D12] text-amber-500"
                />
                Rolling delete per .part (low-storage mode)
              </label>
            )}

            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={dryRun}
                onChange={(e) => setDryRun(e.target.checked)}
                className="h-4 w-4 rounded border-[#252B37] bg-[#0B0D12] text-amber-500"
              />
              Dry Run (preview only)
            </label>
          </div>

          <button
            type="submit"
            disabled={loading || discovering}
            className="flex items-center gap-2 rounded-md bg-blue-600 px-5 py-2 text-sm font-medium text-white transition hover:bg-blue-500 disabled:opacity-50"
          >
            {loading ? (
              <>
                <Loader2 className="h-4 w-4 animate-spin" />
                Processing...
              </>
            ) : (
              <>
                <Archive className="h-4 w-4" />
                {dryRun
                  ? "Preview Pipeline"
                  : discoveredGroups
                    ? `Extract Selected (${selectedCount})`
                    : "Extract & Reclaim Space"}
              </>
            )}
          </button>
        </div>
      </form>

      {!report && !loading && (
        <div className="rounded-lg border border-dashed border-[#252B37] bg-[#151922]/50 px-6 py-10 text-center">
          <Archive className="mx-auto h-8 w-8 text-slate-500" />
          <div className="mt-3 text-sm font-medium text-slate-200">
            Sequential Extract, Delete &amp; Sync Pipeline
          </div>
          <p className="mx-auto mt-1 max-w-xl text-xs text-slate-400">
            Processes multiple archives one group at a time into isolated staging, verifies extraction, deletes source .rar volumes immediately, and optionally syncs extracted pieces into one combined file.
          </p>
        </div>
      )}

      {report && (
        <>
          <div className="grid grid-cols-2 gap-4 md:grid-cols-5">
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">RAR Groups</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-slate-100">
                {report.total_groups}
              </div>
            </div>
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">Extracted</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-blue-400">
                {report.extracted_groups}
              </div>
            </div>
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">Deleted</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-emerald-400">
                {report.deleted_groups}
              </div>
            </div>
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">Skipped</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-amber-400">
                {report.skipped_groups}
              </div>
            </div>
            <div className="rounded-lg border border-[#252B37] bg-[#151922] p-4">
              <div className="text-xs text-slate-400">Space Reclaimed</div>
              <div className="mt-1 text-2xl font-semibold tabular-nums text-emerald-400">
                {report.total_freed_human}
              </div>
            </div>
          </div>

          <div className="rounded-lg border border-[#252B37] bg-[#151922] p-5">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400">
              <span>Extractor: {report.extractor_tool}</span>
              {report.combine_file_path && report.combine_file_bytes ? (
                <span className="text-blue-300">
                  Combined File: {report.combine_file_path} (
                  {formatBytes(report.combine_file_bytes)}
                  {report.combined_pieces
                    ? `, ${report.combined_pieces} piece(s)`
                    : ""}
                  )
                </span>
              ) : null}
            </div>

            {report.results.length === 0 ? (
              <div className="py-8 text-center text-xs text-slate-500">
                No .rar archive groups were found to process.
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[680px] text-left text-xs">
                  <thead>
                    <tr className="border-b border-[#252B37] text-slate-400">
                      <th className="pb-2 font-medium">Archive Group</th>
                      <th className="pb-2 font-medium">Volumes</th>
                      <th className="pb-2 font-medium">Virus Scan</th>
                      <th className="pb-2 font-medium">Extracted</th>
                      <th className="pb-2 font-medium">Deleted</th>
                      <th className="pb-2 text-right font-medium">Freed</th>
                      <th className="pb-2 text-right font-medium">Notes</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#252B37]/60">
                    {report.results.map((item) => (
                      <tr
                        key={item.entry_archive}
                        className="hover:bg-[#0B0D12]/60"
                      >
                        <td className="py-2.5 pr-3 font-mono text-slate-200">
                          {item.group_name}
                        </td>
                        <td className="py-2.5 pr-3 tabular-nums text-slate-400">
                          {item.volumes.length} ({formatBytes(item.archive_bytes)})
                        </td>
                        <td className="py-2.5 pr-3">
                          {item.scan_status ? (
                            <span
                              className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-medium ${item.scan_status === "clean"
                                ? "bg-emerald-500/15 text-emerald-300"
                                : "bg-red-500/15 text-red-300"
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
                          {item.extracted
                            ? `Yes (${item.extracted_files_count ?? 0} file${item.extracted_files_count === 1 ? "" : "s"})`
                            : "No"}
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
                        <td className="py-2.5 pr-3 text-right font-semibold tabular-nums text-emerald-300">
                          {item.freed_bytes > 0
                            ? formatBytes(item.freed_bytes)
                            : "-"}
                        </td>
                        <td className="py-2.5 text-right text-slate-400">
                          <div className="flex items-center justify-end gap-2">
                            <span>
                              {item.error ||
                                item.skipped_reason ||
                                `${item.duration_ms}ms`}
                            </span>
                            {item.scan_status === "infected" &&
                              item.scan_sha256 && (
                                <button
                                  type="button"
                                  disabled={trustingHash === item.scan_sha256}
                                  onClick={() =>
                                    void handleTrustFalsePositive(
                                      item.scan_sha256!,
                                      item.group_name,
                                    )
                                  }
                                  className="rounded bg-amber-500/20 px-2 py-0.5 text-[11px] font-semibold text-amber-300 hover:bg-amber-500/30 disabled:opacity-50"
                                >
                                  {trustingHash === item.scan_sha256
                                    ? "Trusting..."
                                    : "Trust (False Positive)"}
                                </button>
                              )}
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
}
