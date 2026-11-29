import { useEffect, useState } from "react";
import {
  checkBackendHealth,
  fetchSystemInfo,
  type SystemInfo,
} from "@/api/maintenance";
import { JunkCleanerTab } from "@/components/JunkCleanerTab";
import { MaintenanceLogsTab } from "@/components/MaintenanceLogsTab";
import { RarPipelineTab } from "@/components/RarPipelineTab";
import { StorageAnalyzerTab } from "@/components/StorageAnalyzerTab";
import { VirusScannerTab } from "@/components/VirusScannerTab";
import {
  Archive,
  HardDrive,
  Monitor,
  ScrollText,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import { Toaster } from "sonner";
import "./index.css";

type TabId = "storage" | "junk" | "rar" | "scan" | "logs";

const TABS: { id: TabId; label: string; icon: typeof HardDrive }[] = [
  { id: "storage", label: "Storage & Apps", icon: HardDrive },
  { id: "junk", label: "Junk Cleaner", icon: Sparkles },
  { id: "rar", label: "RAR Extract & Combine", icon: Archive },
  { id: "scan", label: "Virus Scanner", icon: ShieldCheck },
  { id: "logs", label: "Maintenance Logs", icon: ScrollText },
];

/**
 * App renders the CustomZip workbench, keeping all 5 tabs mounted (hidden when inactive)
 * so switching tabs preserves scan results, form inputs, and context.
 */
function App() {
  const [activeTab, setActiveTab] = useState<TabId>("storage");
  const [backendOnline, setBackendOnline] = useState<boolean | null>(null);
  const [sysInfo, setSysInfo] = useState<SystemInfo | null>(null);
  const [prefillExtractDir, setPrefillExtractDir] = useState("");
  const [prefillScanPath, setPrefillScanPath] = useState("");

  useEffect(() => {
    checkBackendHealth()
      .then(() => {
        setBackendOnline(true);
        return fetchSystemInfo();
      })
      .then((info) => setSysInfo(info))
      .catch(() => setBackendOnline(false));
  }, []);

  function handleJumpToExtract(dirPath: string) {
    setPrefillExtractDir(dirPath);
    setActiveTab("rar");
  }

  function handleJumpToScan(targetPath: string) {
    setPrefillScanPath(targetPath);
    setActiveTab("scan");
  }

  return (
    <div className="min-h-screen bg-[#0E1116] text-slate-100 antialiased">
      <Toaster theme="dark" position="top-right" richColors />

      <header className="border-b border-[#252B37] bg-[#151922]">
        <div className="mx-auto flex max-w-7xl flex-col justify-between gap-4 px-6 py-4 lg:flex-row lg:items-center">
          <div>
            <h1 className="text-lg font-semibold tracking-tight text-white">
              CustomZip Storage &amp; Archive Studio
            </h1>
            <p className="text-xs text-slate-400">
              Disk space analyzer, smart junk cleaner, sequential RAR extractor, and Defender scanner
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            {sysInfo && (
              <div className="flex flex-wrap items-center gap-2 rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-1.5 text-xs text-slate-200">
                <Monitor className="h-3.5 w-3.5 text-blue-400" />
                <span>
                  PC: <strong>{sysInfo.hostname}</strong> ({sysInfo.username})
                </span>
                {sysInfo.drives?.map((d) => (
                  <span
                    key={d.path}
                    className="rounded border border-[#252B37] bg-[#151922] px-1.5 py-0.5 font-mono text-[11px] tabular-nums text-emerald-400"
                  >
                    {d.path} {d.free_human} free
                  </span>
                ))}
              </div>
            )}

            <div className="flex items-center gap-2 rounded-md border border-[#252B37] bg-[#0B0D12] px-3 py-1.5 text-xs">
              <span
                className={`h-2 w-2 rounded-full ${
                  backendOnline === true
                    ? "bg-emerald-400"
                    : backendOnline === false
                      ? "bg-red-400"
                      : "bg-amber-400"
                }`}
              />
              <span className="text-slate-300">
                {backendOnline === true
                  ? "Backend online"
                  : backendOnline === false
                    ? "Backend offline"
                    : "Connecting..."}
              </span>
            </div>
          </div>
        </div>

        <nav className="mx-auto flex max-w-7xl gap-1 overflow-x-auto px-6">
          {TABS.map((tab) => {
            const Icon = tab.icon;
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setActiveTab(tab.id)}
                className={`flex items-center gap-2 border-b-2 px-4 py-2.5 text-sm font-medium transition ${
                  active
                    ? "border-blue-500 text-blue-400"
                    : "border-transparent text-slate-400 hover:text-slate-200"
                }`}
              >
                <Icon className="h-4 w-4" />
                {tab.label}
              </button>
            );
          })}
        </nav>
      </header>

      <main className="mx-auto max-w-7xl px-6 py-6">
        <div className={activeTab === "storage" ? "block" : "hidden"}>
          <StorageAnalyzerTab
            drives={sysInfo?.drives}
            onExtractFolder={handleJumpToExtract}
            onScanPath={handleJumpToScan}
          />
        </div>
        <div className={activeTab === "junk" ? "block" : "hidden"}>
          <JunkCleanerTab />
        </div>
        <div className={activeTab === "rar" ? "block" : "hidden"}>
          <RarPipelineTab prefillSourceDir={prefillExtractDir} />
        </div>
        <div className={activeTab === "scan" ? "block" : "hidden"}>
          <VirusScannerTab prefillTargetPath={prefillScanPath} />
        </div>
        <div className={activeTab === "logs" ? "block" : "hidden"}>
          <MaintenanceLogsTab />
        </div>
      </main>
    </div>
  );
}

export default App;
