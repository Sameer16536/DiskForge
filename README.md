# CustomZip — Storage & Archive Studio

CustomZip is a Windows-first **disk space analyzer, smart junk cleaner, low-storage sequential `.rar` extractor/combiner, and antivirus + static binary inspector** built in **Go** (`apps/backend`) and **React + TypeScript + Tailwind CSS** (`apps/frontend`) on top of `go-boilerplate`.

It runs in **Standalone Mode** by default — no PostgreSQL or Redis setup is required to run locally.

---

## Key Capabilities

1. **Storage & Installed App Space Analyzer**
   - Queries live Windows drive capacity (`GetDiskFreeSpaceExW`) and host identity (`hostname`, `username`, mounted drives).
   - Walks drives/folders using a bounded **min-heap** (`O(TopN)` memory) to report the largest folders, largest files, and space breakdown by file extension (Top 20–500).
   - Enumerates installed Windows applications from `HKLM` / `WOW6432Node` / `HKCU` Uninstall registry keys.
   - Displays shortened file names with a slide-over **Detail Drawer** for full path copy and one-click cross-tab actions.

2. **Smart Junk & Temporary File Cleaner**
   - Scans Windows User Temp (`%TEMP%`), `C:\Windows\Temp`, `CrashDumps`, `go-build` cache, `npm-cache`, `SoftwareDistribution\Download`, and optional stale `.tmp`/`.bak`/`.old`/`.dmp` files (>7 days).
   - Provides **One-Click Auto-Clean Safe** (deletes only `safe` items, skipping locked/in-use files) and **Manual Selective Delete** with protected system root guards.

3. **Low-Storage Sequential `.rar` Extract, Verify, Delete & Combine**
   - Discovers standalone `.rar` files and multi-volume `.partN.rar` sets (`discoverRarGroups`).
   - Processes **one archive/group at a time**:
     1. Optional Windows Defender virus scan (`-DisableRemediation` so nothing is silently deleted).
     2. Extracts into `output_dir` via `UnRAR.exe` or `7z.exe`.
     3. Verifies exit code `0`.
     4. Immediately deletes the `.rar` volume(s) to reclaim storage before moving to the next archive.
   - Optionally streams all extracted files into one combined file (`combine_file_path`) using a fixed 1 MiB buffer while removing intermediate pieces.
   - Includes **Dry Run** mode to preview actions safely.

4. **Transparent Virus Scanner & Zero-Execution Static Inspector**
   - Runs `MpCmdRun.exe -Scan -ScanType 3 -DisableRemediation` (or `clamscan`), computes **SHA-256**, queries Defender signature version (`Get-MpComputerStatus`), and lists `.rar` contents via `UnRAR.exe lb` without extracting to disk.
   - **Static Behavior Inspector** (`UnRAR.exe p -inul` + Go `debug/pe`): inspects `.exe`, `.dll`, `.bat`, `.ps1`, `.cmd`, `.vbs` entries **in memory without executing or writing executables to disk**, extracting PE imports, risk capabilities, URLs, readable strings, or script source.
   - **Copy Report for AI / Open in Notepad / VS Code**: saves a safe read-only `.report.txt` file in `apps/backend/logs/inspections/` so you can review or paste it into any AI assistant.
   - **False-Positive Allowlist**: trust specific SHA-256 hashes (`logs/trusted_hashes.json`) to allow extraction of verified false positives.

5. **Persistent Maintenance Logs**
   - Every backend action, scan, extraction, deletion, and error is logged in JSON lines to `apps/backend/logs/maintenance.log` and viewable in the **Maintenance Logs** tab.

---

## Prerequisites

- **Go** `1.24+` (tested with `go1.25.5` on `windows/amd64`)
- **Node.js** `20+` and **Bun** (`bun install`) or `npm`
- **WinRAR** (`C:\Program Files\WinRAR\UnRAR.exe`) or **7-Zip** (`C:\Program Files\7-Zip\7z.exe`) for `.rar` extraction and in-memory entry inspection
- **Windows Defender** (`C:\Program Files\Windows Defender\MpCmdRun.exe`) or **ClamAV** (`clamscan`) for virus scanning

---

## Quick Setup & Running the App

### 1. Install Frontend Dependencies
From the repository root:
```powershell
bun install
```

### 2. Build & Start the Go Backend
```powershell
cd apps/backend
go build -o customzip-server.exe ./cmd/go-boilerplate
.\customzip-server.exe serve
```
The backend listens on `http://localhost:8080` by default.
> **Note:** To inspect or restore Windows Defender's Quarantine store from the UI, start `.\customzip-server.exe serve` from an **Administrator** PowerShell. Normal scanning, storage analysis, junk cleaning, and `.rar` extraction do **not** require Administrator privileges.

### 3. Start the Frontend Dashboard
In a second terminal:
```powershell
cd apps/frontend
npx vite --port 3000
```
Open **http://localhost:3000** in your browser. Vite proxies `/api/*` and `/status` to `http://localhost:8080`.

---

## CLI Usage (Optional, Without UI)

You can also run every workflow directly from `apps/backend`:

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

## HTTP API Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/status` | Backend health check |
| `GET` | `/api/v1/system/info` | Hostname, username, OS/arch, and mounted drives |
| `POST` | `/api/v1/storage/analyze` | Analyze folders, files, extensions, and installed apps |
| `GET` | `/api/v1/storage/apps` | List installed applications and sizes |
| `POST` | `/api/v1/cleanup/scan` | Scan temp/cache/stale junk locations |
| `POST` | `/api/v1/cleanup/delete` | Auto-clean safe junk or delete selected paths |
| `POST` | `/api/v1/rar/scan` | Scan file or folder with Defender/ClamAV + `.rar` listing |
| `POST` | `/api/v1/rar/inspect-entry` | Zero-execution in-memory PE/script static analysis |
| `POST` | `/api/v1/rar/open-in-editor` | Save `.report.txt` and open in Notepad or VS Code |
| `POST` | `/api/v1/rar/extract` | Sequential scan -> extract -> verify -> delete -> combine |
| `GET` | `/api/v1/rar/quarantine` | List Defender quarantine & trusted SHA-256 allowlist |
| `POST` | `/api/v1/rar/trust` | Add SHA-256 to false-positive allowlist |
| `POST` | `/api/v1/rar/quarantine/restore` | Restore item from Defender quarantine (requires Admin) |
| `GET` | `/api/v1/logs` | Read recent entries from `logs/maintenance.log` |

---

## Testing

```powershell
# Backend unit tests
cd apps/backend
go test -v ./internal/service/...

# Frontend typecheck & production build
cd apps/frontend
npx tsc --noEmit
npx vite build
```
