import { useEffect, useRef, useState } from "react";
import { formatBytes } from "@/api/maintenance";
import {
  Archive,
  Check,
  Copy,
  File as FileIcon,
  Folder,
  FolderSearch,
  ShieldCheck,
  X,
} from "lucide-react";
import { toast } from "sonner";

export interface InspectedItem {
  kind: "folder" | "file";
  path: string;
  sizeBytes: number;
  sizeHuman: string;
  fileCount?: number;
  extension?: string;
  modTime?: string;
}

interface DetailDrawerProps {
  item: InspectedItem | null;
  onClose: () => void;
  onAnalyzeFolder: (path: string) => void;
  onExtractFolder: (path: string) => void;
  onScanPath: (path: string, kind: "file" | "folder") => void;
}

function getParentDir(filePath: string): string {
  const normalized = filePath.replace(/\//g, "\\").replace(/\\+$/, "");
  const idx = normalized.lastIndexOf("\\");
  if (idx === -1) return normalized;
  const parent = normalized.slice(0, idx);
  return /^[a-zA-Z]:$/.test(parent) ? `${parent}\\` : parent;
}

/**
 * DetailDrawer slides open when a user clicks any folder or file row,
 * showing the full untruncated path, exact byte count, metadata, and
 * direct one-click actions to drill down, extract RARs, or scan for viruses.
 */
export function DetailDrawer({
  item,
  onClose,
  onAnalyzeFolder,
  onExtractFolder,
  onScanPath,
}: DetailDrawerProps) {
  const [copied, setCopied] = useState(false);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    setCopied(false);
    return () => {
      if (copyTimerRef.current) {
        clearTimeout(copyTimerRef.current);
      }
    };
  }, [item]);

  useEffect(() => {
    if (!item) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [item, onClose]);

  if (!item) return null;

  async function handleCopy() {
    if (!item) return;
    try {
      await navigator.clipboard.writeText(item.path);
      setCopied(true);
      toast.success("Full path copied");
      if (copyTimerRef.current) clearTimeout(copyTimerRef.current);
      copyTimerRef.current = setTimeout(() => setCopied(false), 1800);
    } catch {
      toast.error("Could not copy path");
    }
  }

  const targetDirForExtract =
    item.kind === "folder" ? item.path : getParentDir(item.path);

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={item.kind === "folder" ? "Folder details" : "File details"}
      className="fixed inset-0 z-50 flex justify-end bg-black/55 backdrop-blur-[1px]"
    >
      <div className="fixed inset-0" onClick={onClose} aria-hidden="true" />
      <aside className="relative z-10 flex h-full w-full max-w-md flex-col border-l border-[#252B37] bg-[#151922] p-6 shadow-2xl">
        <div className="flex items-start justify-between gap-3 border-b border-[#252B37] pb-4">
          <div className="flex items-center gap-2.5">
            {item.kind === "folder" ? (
              <Folder className="h-5 w-5 text-amber-400" />
            ) : (
              <FileIcon className="h-5 w-5 text-blue-400" />
            )}
            <h2 className="text-base font-semibold text-slate-100">
              {item.kind === "folder" ? "Folder details" : "File details"}
            </h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md p-1 text-slate-400 transition hover:bg-[#252B37] hover:text-slate-100"
            aria-label="Close details"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-5 flex-1 space-y-5 overflow-y-auto">
          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <span className="text-xs font-medium text-slate-400">
                Full path
              </span>
              <button
                type="button"
                onClick={() => void handleCopy()}
                className="flex items-center gap-1 rounded border border-[#252B37] bg-[#0E1116] px-2 py-0.5 text-xs text-slate-300 transition hover:border-slate-600"
              >
                {copied ? (
                  <Check className="h-3 w-3 text-emerald-400" />
                ) : (
                  <Copy className="h-3 w-3" />
                )}
                {copied ? "Copied" : "Copy"}
              </button>
            </div>
            <div className="break-all rounded-lg border border-[#252B37] bg-[#0B0D12] p-3 font-mono text-xs leading-relaxed text-slate-200">
              {item.path}
            </div>
          </div>

          <dl className="grid grid-cols-2 gap-3 text-xs">
            <div className="rounded-lg border border-[#252B37] bg-[#0B0D12] p-3">
              <dt className="text-slate-400">Size</dt>
              <dd className="mt-1 text-base font-semibold tabular-nums text-slate-100">
                {item.sizeHuman}
              </dd>
              <dd className="mt-0.5 font-mono text-[11px] tabular-nums text-slate-500">
                {item.sizeBytes.toLocaleString()} bytes
              </dd>
            </div>

            {item.kind === "folder" ? (
              <div className="rounded-lg border border-[#252B37] bg-[#0B0D12] p-3">
                <dt className="text-slate-400">Contained files</dt>
                <dd className="mt-1 text-base font-semibold tabular-nums text-slate-100">
                  {(item.fileCount ?? 0).toLocaleString()}
                </dd>
                <dd className="mt-0.5 text-[11px] text-slate-500">
                  Avg{" "}
                  {item.fileCount
                    ? formatBytes(Math.round(item.sizeBytes / item.fileCount))
                    : "0 B"}
                  /file
                </dd>
              </div>
            ) : (
              <div className="rounded-lg border border-[#252B37] bg-[#0B0D12] p-3">
                <dt className="text-slate-400">Type &amp; modified</dt>
                <dd className="mt-1 font-mono text-sm font-semibold text-slate-100">
                  {item.extension || "file"}
                </dd>
                <dd className="mt-0.5 text-[11px] text-slate-500">
                  {item.modTime
                    ? new Date(item.modTime).toLocaleString()
                    : "-"}
                </dd>
              </div>
            )}
          </dl>

          <div className="space-y-2 border-t border-[#252B37] pt-4">
            <div className="text-xs font-medium text-slate-400">Actions</div>

            {item.kind === "folder" && (
              <button
                type="button"
                onClick={() => {
                  onAnalyzeFolder(item.path);
                  onClose();
                }}
                className="flex w-full items-center gap-2.5 rounded-lg border border-[#252B37] bg-[#0E1116] px-3.5 py-2.5 text-left text-xs font-medium text-slate-200 transition hover:border-blue-500/60 hover:bg-blue-500/10"
              >
                <FolderSearch className="h-4 w-4 text-blue-400" />
                Analyze inside this folder
              </button>
            )}

            <button
              type="button"
              onClick={() => {
                onExtractFolder(targetDirForExtract);
                onClose();
              }}
              className="flex w-full items-center gap-2.5 rounded-lg border border-[#252B37] bg-[#0E1116] px-3.5 py-2.5 text-left text-xs font-medium text-slate-200 transition hover:border-amber-500/60 hover:bg-amber-500/10"
            >
              <Archive className="h-4 w-4 text-amber-400" />
              {item.kind === "folder"
                ? "Extract .rar archives in this folder"
                : "Open parent folder in RAR Extractor"}
            </button>

            <button
              type="button"
              onClick={() => {
                onScanPath(item.path, item.kind);
                onClose();
              }}
              className="flex w-full items-center gap-2.5 rounded-lg border border-[#252B37] bg-[#0E1116] px-3.5 py-2.5 text-left text-xs font-medium text-slate-200 transition hover:border-emerald-500/60 hover:bg-emerald-500/10"
            >
              <ShieldCheck className="h-4 w-4 text-emerald-400" />
              Scan with Windows Defender
            </button>
          </div>
        </div>
      </aside>
    </div>
  );
}
