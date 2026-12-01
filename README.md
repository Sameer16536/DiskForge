# DiskForge

DiskForge is a **local, Windows-first PC maintenance workbench** for **disk space analysis, smart junk cleanup, low-storage multi-archive `.rar` extraction/syncing, and transparent antivirus + zero-execution static binary inspection**.

- **100% Local & Private:** Designed to run directly on your individual PC. It binds to `127.0.0.1:8080` by default, stores **zero data externally**, and requires **no cloud hosting, PostgreSQL, or Redis** (Standalone Mode is enabled by default).

---

## Required Downloads & Prerequisites

Install the tools below on your PC before building or running DiskForge:

| Tool | Purpose | Required? | Official Download Link |
| :--- | :--- | :--- | :--- |
| **Go (`1.24+`)** | Compiles and runs the local Go backend & CLI | **Required** | [Download Go (`go.dev/dl`)](https://go.dev/dl/) |
| **Bun (`1.2+`)** | Installs workspace packages & runs frontend scripts | **Required** (or Node.js) | [Download Bun (`bun.sh`)](https://bun.sh/) |
| **Node.js (`22+`)** | JavaScript runtime for Vite/TypeScript tooling | **Required** | [Download Node.js (`nodejs.org`)](https://nodejs.org/en/download) |
| **WinRAR / UnRAR** | Extracts `.rar` archives & enables in-memory `.rar` entry inspection (`UnRAR.exe`) | **Required** (or 7-Zip) | [Download WinRAR (`win-rar.com`)](https://www.win-rar.com/download.html) · [CLI UnRAR (`rarlab.com`)](https://www.rarlab.com/rar_add.htm) |
| **7-Zip** | Alternative `.rar` extractor (`7z.exe`) if WinRAR is not installed | Optional fallback | [Download 7-Zip (`7-zip.org`)](https://www.7-zip.org/download.html) |
| **Windows Defender** | Malware scanning (`MpCmdRun.exe`) & quarantine inspection | Built into Windows 10/11 | Included with Windows |
| **ClamAV** | Alternative open-source antivirus CLI (`clamscan`) | Optional alternative | [Download ClamAV (`clamav.net`)](https://www.clamav.net/downloads) |
| **Git** | Cloning and updating the repository | Optional | [Download Git (`git-scm.com`)](https://git-scm.com/downloads) |

> **Note:** DiskForge automatically searches standard install paths (`C:\Program Files\WinRAR\UnRAR.exe`, `C:\Program Files\7-Zip\7z.exe`, `C:\Program Files\Windows Defender\MpCmdRun.exe`, and `C:\ProgramData\Microsoft\Windows Defender\Platform\*\MpCmdRun.exe`) as well as your system `PATH`.

---

## Key Capabilities

1. **Storage & Installed App Space Analyzer**
   - Queries live Windows drive capacity (`GetDiskFreeSpaceExW`) and local PC identity (`hostname`, `username`, mounted drives).
   - Walks drives/folders using a bounded **min-heap** (`O(TopN)` memory) and bottom-up folder rollup to report the largest folders, largest files, and extension breakdown (Top 20–500).
   - Enumerates installed Windows applications from `HKLM` / `WOW6432Node` / `HKCU` Uninstall registry keys.
   - Slide-over **Detail Drawer** for full untruncated path copy and one-click cross-tab actions.

2. **Smart Junk & Temporary File Cleaner**
   - Scans `%TEMP%`, `%SystemRoot%\Temp`, `CrashDumps`, `go-build` cache, `npm-cache`, `SoftwareDistribution\Download`, and optional stale `.tmp`/`.bak`/`.old`/`.dmp` files (>7 days).
   - **Confirmation-guarded** One-Click Safe Auto-Clean and Selective Delete with symlink/junction checks and protected OS path guards.

3. **Multi-Archive Sequential `.rar` Extract, Delete & Sync Pipeline**
   - **Extract Multiple Archives at Once:** Discover all `.rar` and multi-volume `.partN.rar` sets in a folder and pick specific archives via checkboxes, OR paste multiple `.rar` file paths across different folders (`source_files`).
   - **Synced Extract → Verify → Delete → Combine Flow:**
     1. Optional antivirus scan across every volume (`-DisableRemediation` so nothing is silently quarantined).
     2. Pre-extract **Zip-Slip path traversal check** (`..`, absolute/drive-letter entry paths rejected).
     3. Extracts each archive group into an **isolated per-group staging directory** inside `output_dir` so pre-existing files are never touched or mixed up.
     4. Verifies extraction succeeded, then **immediately deletes the source `.rar` volume(s)** to reclaim disk space before moving to the next archive.
     5. **Syncs extracted files cleanly:** either streams only this run's newly extracted pieces in deterministic order into `combine_file_path` (using a fixed 1 MiB buffer and cleaning up intermediate pieces when `delete_after_extract` is enabled) or moves them cleanly into `output_dir`.
   - Includes **Dry Run** mode to preview groups, sizes, and missing-part warnings safely.

4. **Transparent Virus Scanner & Zero-Execution Static Inspector**
   - Runs `MpCmdRun.exe -Scan -ScanType 3 -DisableRemediation` (or `clamscan`), computes **SHA-256**, queries Defender signature version (`Get-MpComputerStatus`), and lists `.rar` contents via `UnRAR.exe lb` without extracting to disk.
   - **In-Memory Static Behavior Inspector** (`UnRAR.exe p -inul` + Go `debug/pe`): inspects `.exe`, `.dll`, `.bat`, `.ps1`, `.cmd`, `.vbs` entries purely in memory (25 MiB cap, never written to disk or executed), extracting PE imports, risk capabilities, embedded URLs, readable strings, or script preview.
   - **Copy Report for AI / Open in Notepad / VS Code**: saves a read-only `.report.txt` file in `apps/backend/logs/inspections/`.
   - **False-Positive Allowlist**: trust verified SHA-256 hashes (`apps/backend/logs/trusted_hashes.json`) using atomic writes.

5. **Persistent Local Maintenance Logs**
   - All backend actions are logged as pure JSON lines to `apps/backend/logs/maintenance.log` and viewable in the **Maintenance Logs** tab.

---

## Quick Setup & Running Locally

### 1. Install JavaScript Dependencies
From the repository root:
```powershell
bun install
```

### 2. Build & Start the Go Backend
```powershell
cd apps/backend
go build -o diskforge-server.exe ./cmd/go-boilerplate
.\diskforge-server.exe serve
```
The backend binds locally to **`http://127.0.0.1:8080`** by default (Standalone Mode — no database or Redis needed).

> **Administrator Tip:** To list or restore items from Windows Defender's Quarantine store in the UI, launch `.\diskforge-server.exe serve` from an **Administrator** PowerShell. All other features (storage analysis, junk cleanup, RAR extraction/combining, virus scanning, static inspection) work under a normal user account.

### 3. Start the Frontend Dashboard
In a second terminal from `apps/frontend` (or root with `bun run dev`):
```powershell
cd apps/frontend
bun run dev
```
Open **`http://localhost:3000`** in your browser. Vite proxies `/api/*` and `/status` directly to `http://127.0.0.1:8080`.

---

## CLI Usage (Without Browser UI)

Every core workflow can also be run directly from `apps/backend`:

```powershell
# Analyze disk space and installed apps
go run ./cmd/go-boilerplate analyze -path C:\ -top 25 -apps

# Scan .rar files for viruses with SHA-256
go run ./cmd/go-boilerplate scan -path "D:\Downloads\Compressed" -rar-only -sha256

# Dry-run sequential RAR extract + delete + combine
go run ./cmd/go-boilerplate extract -src "D:\Rars" -out "D:\Extracted" -combine "D:\Combined\all.bin" -delete -scan -dry-run

# Live run (remove -dry-run)
go run ./cmd/go-boilerplate extract -src "D:\Rars" -out "D:\Extracted" -combine "D:\Combined\all.bin" -delete -scan
```

---

## HTTP API Endpoints (Localhost Only)

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/status` | Backend health check |
| `GET` | `/api/v1/system/info` | Local PC hostname, username, OS/arch, and mounted drives |
| `POST` | `/api/v1/storage/analyze` | Analyze folders, files, extensions, and installed apps |
| `GET` | `/api/v1/storage/apps` | List installed applications and sizes |
| `POST` | `/api/v1/cleanup/scan` | Scan temp/cache/stale junk locations |
| `POST` | `/api/v1/cleanup/delete` | Auto-clean safe junk or delete selected paths |
| `POST` | `/api/v1/rar/scan` | Scan file or folder with Defender/ClamAV + `.rar` listing |
| `POST` | `/api/v1/rar/discover` | Discover & group `.rar` / `.partN.rar` archives before extraction |
| `POST` | `/api/v1/rar/extract` | Sequential scan → isolated stage extract → verify → delete → sync/combine |
| `POST` | `/api/v1/rar/inspect-entry` | Zero-execution in-memory PE/script static analysis |
| `POST` | `/api/v1/rar/open-in-editor` | Save `.report.txt` and open in Notepad or VS Code |
| `GET` | `/api/v1/rar/quarantine` | List Defender quarantine & trusted SHA-256 allowlist |
| `POST` | `/api/v1/rar/trust` | Add SHA-256 to false-positive allowlist |
| `POST` | `/api/v1/rar/quarantine/restore` | Restore item from Defender quarantine (requires Admin) |
| `GET` | `/api/v1/logs` | Tail recent JSON entries from `logs/maintenance.log` |

---

## Testing & Verification

```powershell
# Backend unit tests
cd apps/backend
go test -v ./...

# Frontend typecheck, lint, & production build
cd apps/frontend
bun run typecheck
bun run lint
bun run build
```
