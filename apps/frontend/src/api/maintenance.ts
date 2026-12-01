import axios from "axios";

/**
 * Base HTTP client for the DiskForge Go backend running locally on the user's PC.
 * In Vite dev mode, relative paths ("") proxy cleanly to http://127.0.0.1:8080.
 */
const api = axios.create({
  baseURL: import.meta.env.DEV ? "" : import.meta.env.VITE_API_URL || "",
  timeout: 180_000,
  headers: {
    "Content-Type": "application/json",
  },
});

/**
 * Extracts a human-readable error message from Axios/backend HTTPError JSON payloads
 * so validation and service errors surface cleanly in toasts.
 */
export function extractApiError(
  err: unknown,
  fallback = "Request failed",
): string {
  if (
    axios.isAxiosError<{
      error?: string;
      message?: string;
      errors?: Array<{ field?: string; error?: string }>;
    }>(err)
  ) {
    const data = err.response?.data;
    if (data?.errors && data.errors.length > 0) {
      return data.errors
        .map((fe) => (fe.field ? `${fe.field}: ${fe.error}` : fe.error))
        .filter(Boolean)
        .join("; ");
    }
    return data?.error || data?.message || err.message || fallback;
  }
  return err instanceof Error ? err.message : fallback;
}

export function isAbortError(err: unknown): boolean {
  return axios.isCancel(err);
}

export interface DiskVolumeInfo {
  path: string;
  total_bytes: number;
  free_bytes: number;
  used_bytes: number;
  total_human: string;
  free_human: string;
  used_human: string;
  used_percent: number;
}

export interface SystemInfo {
  hostname: string;
  username: string;
  os: string;
  arch: string;
  num_cpu: number;
  drives: DiskVolumeInfo[];
}

export interface JunkSuggestion {
  id: string;
  category: string;
  path: string;
  description: string;
  size_bytes: number;
  size_human: string;
  file_count: number;
  safety_level: "safe" | "caution";
  is_directory: boolean;
}

export interface JunkScanReport {
  scanned_at: string;
  total_bytes: number;
  total_human: string;
  safe_bytes: number;
  safe_human: string;
  suggestion_count: number;
  suggestions: JunkSuggestion[];
}

export interface DeleteJunkResult {
  path: string;
  deleted_files: number;
  skipped_files: number;
  freed_bytes: number;
  freed_human: string;
  error?: string;
}

export interface DeleteJunkReport {
  completed_at: string;
  auto_safe_only: boolean;
  total_freed_bytes: number;
  total_freed_human: string;
  deleted_files: number;
  skipped_files: number;
  results: DeleteJunkResult[];
}

export interface TrustedHashEntry {
  sha256: string;
  note?: string;
  added_at: string;
}

export interface QuarantineResponse {
  quarantine: {
    supported: boolean;
    requires_admin?: boolean;
    raw_output: string;
    items: string[];
  };
  trusted_hashes: TrustedHashEntry[];
}

export interface CapabilityFlag {
  category: string;
  severity: "info" | "medium" | "high";
  evidence: string;
}

export interface StaticInspectReport {
  archive_path: string;
  entry_path: string;
  size_bytes: number;
  sha256: string;
  kind: "pe_binary" | "script" | "other";
  risk_level: "low" | "medium" | "high";
  summary: string;
  architecture?: string;
  is_dll?: boolean;
  compile_time?: string;
  imported_dlls?: string[];
  capabilities: CapabilityFlag[];
  extracted_urls?: string[];
  readable_strings?: string[];
  script_preview?: string;
  ai_report_text?: string;
}

export interface FolderEntry {
  path: string;
  size_bytes: number;
  size_human: string;
  file_count: number;
}

export interface FileEntry {
  path: string;
  size_bytes: number;
  size_human: string;
  extension: string;
  mod_time: string;
}

export interface ExtensionStat {
  extension: string;
  file_count: number;
  total_bytes: number;
  size_human: string;
}

export interface AppEntry {
  name: string;
  version?: string;
  publisher?: string;
  install_location?: string;
  size_bytes: number;
  size_human: string;
  source: string;
}

export interface StorageReport {
  root_path: string;
  scanned_at: string;
  duration_ms: number;
  total_bytes: number;
  total_human: string;
  file_count: number;
  folder_count: number;
  skipped_errors: number;
  disk_info?: DiskVolumeInfo;
  top_folders: FolderEntry[];
  top_files: FileEntry[];
  by_extension: ExtensionStat[];
  installed_apps?: AppEntry[];
}

export interface AnalyzeRequest {
  root_path: string;
  top_n: number;
  include_apps: boolean;
}

export type ScanStatus = "clean" | "infected" | "error";

export interface ScanFileResult {
  file_path: string;
  size_bytes: number;
  sha256?: string;
  status: ScanStatus;
  engine: string;
  command_executed?: string;
  exit_code: number;
  threat_info?: string;
  raw_output?: string;
  archive_total_entries?: number;
  archive_entries?: string[];
  risky_files?: string[];
  duration_ms: number;
}

export interface ScanReport {
  target_path: string;
  engine: string;
  engine_path?: string;
  scan_method?: string;
  signature_version?: string;
  signature_updated?: string;
  scanned_at: string;
  duration_ms: number;
  total_files: number;
  clean_count: number;
  infected_count: number;
  error_count: number;
  results: ScanFileResult[];
}

export interface ScanRequest {
  target_path: string;
  scanner_path?: string;
  rar_only: boolean;
  include_sha256: boolean;
}

export interface RarGroup {
  group_name: string;
  entry_archive: string;
  all_volumes: string[];
  total_bytes: number;
  total_human: string;
  is_multi_part: boolean;
  warning?: string;
}

export interface DiscoverRarReport {
  source_dir?: string;
  total_groups: number;
  total_bytes: number;
  total_human: string;
  groups: RarGroup[];
}

export interface ExtractRequest {
  source_dir?: string;
  source_files?: string[];
  output_dir: string;
  combine_file_path?: string;
  delete_after_extract: boolean;
  rolling_volume_delete?: boolean;
  scan_before_extract: boolean;
  dry_run: boolean;
  unrar_path?: string;
  scanner_path?: string;
  password?: string;
}

export interface GroupExtractResult {
  group_name: string;
  entry_archive: string;
  volumes: string[];
  archive_bytes: number;
  scan_status?: ScanStatus;
  scan_sha256?: string;
  extracted: boolean;
  extracted_files_count?: number;
  deleted: boolean;
  freed_bytes: number;
  free_space_after_bytes?: number;
  skipped_reason?: string;
  error?: string;
  duration_ms: number;
}

export interface ExtractReport {
  source_dir?: string;
  source_files?: string[];
  output_dir: string;
  combine_file_path?: string;
  combine_file_bytes?: number;
  combined_pieces?: number;
  dry_run: boolean;
  extractor_tool: string;
  started_at: string;
  duration_ms: number;
  total_groups: number;
  extracted_groups: number;
  deleted_groups: number;
  skipped_groups: number;
  total_freed_bytes: number;
  total_freed_human: string;
  results: GroupExtractResult[];
}

export interface MaintenanceLogEntry {
  level?: string;
  time?: string;
  message?: string;
  operation?: string;
  [key: string]: unknown;
}

export interface MaintenanceLogsResponse {
  log_file: string;
  count: number;
  entries: MaintenanceLogEntry[];
}

/** Checks whether the Go backend server is reachable via GET /status. */
export async function checkBackendHealth(signal?: AbortSignal): Promise<{
  status: string;
  environment?: string;
}> {
  const { data } = await api.get<{ status: string; environment?: string }>(
    "/status",
    { signal, timeout: 10_000 },
  );
  return data;
}

/** Runs storage space analysis for folders, files, extensions, and optionally installed apps. */
export async function analyzeStorage(
  payload: AnalyzeRequest,
  signal?: AbortSignal,
): Promise<StorageReport> {
  const { data } = await api.post<StorageReport>(
    "/api/v1/storage/analyze",
    payload,
    { signal, timeout: 600_000 },
  );
  return data;
}

/** Lists installed applications and their reported disk footprints. */
export async function listInstalledApps(signal?: AbortSignal): Promise<{
  count: number;
  apps: AppEntry[];
}> {
  const { data } = await api.get<{ count: number; apps: AppEntry[] }>(
    "/api/v1/storage/apps",
    { signal },
  );
  return data;
}

/** Scans a file or folder for viruses using Windows Defender or ClamAV. */
export async function scanForViruses(
  payload: ScanRequest,
  signal?: AbortSignal,
): Promise<ScanReport> {
  const { data } = await api.post<ScanReport>("/api/v1/rar/scan", payload, {
    signal,
    timeout: 600_000,
  });
  return data;
}

/** Discovers standalone and multi-volume .rar groups from a folder or explicit file paths. */
export async function discoverRarArchives(
  payload: { source_dir?: string; source_files?: string[] },
  signal?: AbortSignal,
): Promise<DiscoverRarReport> {
  const { data } = await api.post<DiscoverRarReport>(
    "/api/v1/rar/discover",
    payload,
    { signal },
  );
  return data;
}

/** Runs the sequential RAR scan -> extract -> verify -> delete -> combine pipeline. */
export async function runRarPipeline(
  payload: ExtractRequest,
  signal?: AbortSignal,
): Promise<ExtractReport> {
  const { data } = await api.post<ExtractReport>(
    "/api/v1/rar/extract",
    payload,
    { signal, timeout: 14_400_000 },
  );
  return data;
}

/** Fetches recent structured entries from the backend maintenance log file. */
export async function fetchMaintenanceLogs(
  limit = 100,
  signal?: AbortSignal,
): Promise<MaintenanceLogsResponse> {
  const { data } = await api.get<MaintenanceLogsResponse>("/api/v1/logs", {
    params: { limit },
    signal,
  });
  return data;
}

/** Fetches host PC identity (hostname, username, OS, mounted drives). */
export async function fetchSystemInfo(
  signal?: AbortSignal,
): Promise<SystemInfo> {
  const { data } = await api.get<SystemInfo>("/api/v1/system/info", {
    signal,
    timeout: 15_000,
  });
  return data;
}

/** Scans standard Windows temp/cache folders and optional path for junk files. */
export async function scanJunk(
  extraPath?: string,
  signal?: AbortSignal,
): Promise<JunkScanReport> {
  const { data } = await api.post<JunkScanReport>(
    "/api/v1/cleanup/scan",
    {
      extra_path: extraPath || undefined,
    },
    { signal },
  );
  return data;
}

/** Deletes either safe junk automatically or user-selected paths manually. */
export async function deleteJunk(
  payload: {
    paths?: string[];
    auto_safe_only: boolean;
  },
  signal?: AbortSignal,
): Promise<DeleteJunkReport> {
  const { data } = await api.post<DeleteJunkReport>(
    "/api/v1/cleanup/delete",
    {
      paths: payload.paths || [],
      auto_safe_only: payload.auto_safe_only,
    },
    { signal },
  );
  return data;
}

/** Fetches Windows Defender quarantine list and trusted false-positive SHA-256 hashes. */
export async function fetchQuarantineAndTrusted(
  signal?: AbortSignal,
): Promise<QuarantineResponse> {
  const { data } = await api.get<QuarantineResponse>("/api/v1/rar/quarantine", {
    signal,
  });
  return data;
}

/** Adds a SHA-256 hash to the false-positive allowlist so RAR extraction can proceed. */
export async function trustHash(
  sha256: string,
  note?: string,
  signal?: AbortSignal,
): Promise<void> {
  await api.post("/api/v1/rar/trust", { sha256, note }, { signal });
}

/** Attempts to restore a quarantined false-positive item via Windows Defender. */
export async function restoreQuarantinedItem(
  name: string,
  signal?: AbortSignal,
): Promise<{ restored: boolean; output: string }> {
  const { data } = await api.post<{ restored: boolean; output: string }>(
    "/api/v1/rar/quarantine/restore",
    { name },
    { signal },
  );
  return data;
}

/** Statically inspects a single .exe/.dll/.bat/.ps1 inside a .rar in memory (no execution). */
export async function inspectArchiveEntry(
  archivePath: string,
  entryPath: string,
  signal?: AbortSignal,
): Promise<StaticInspectReport> {
  const { data } = await api.post<StaticInspectReport>(
    "/api/v1/rar/inspect-entry",
    {
      archive_path: archivePath,
      entry_path: entryPath,
    },
    { signal },
  );
  return data;
}

/** Saves a read-only .txt inspection report and opens it in Notepad or VS Code. */
export async function openInspectionInEditor(
  editor: "notepad" | "vscode",
  fileName: string,
  content: string,
  signal?: AbortSignal,
): Promise<{ opened: boolean; path: string }> {
  const { data } = await api.post<{ opened: boolean; path: string }>(
    "/api/v1/rar/open-in-editor",
    {
      editor,
      file_name: fileName,
      content,
    },
    { signal },
  );
  return data;
}

/** Formats a raw byte count into human-readable IEC units for UI display. */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const units = ["KB", "MB", "GB", "TB", "PB", "EB"];
  let val = bytes / 1024;
  let idx = 0;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(2)} ${units[idx]}`;
}
