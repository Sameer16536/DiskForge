import {
  Suspense,
  lazy,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import {
  checkBackendHealth,
  fetchSystemInfo,
  isAbortError,
  type SystemInfo,
} from "@/api/maintenance";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import {
  Archive,
  HardDrive,
  Loader2,
  Monitor,
  RefreshCw,
  ScrollText,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import { Toaster } from "sonner";
import "./index.css";

const StorageAnalyzerTab = lazy(() =>
  import("@/components/StorageAnalyzerTab").then((m) => ({
    default: m.StorageAnalyzerTab,
  })),
);
const JunkCleanerTab = lazy(() =>
  import("@/components/JunkCleanerTab").then((m) => ({
    default: m.JunkCleanerTab,
  })),
);
const RarPipelineTab = lazy(() =>
  import("@/components/RarPipelineTab").then((m) => ({
    default: m.RarPipelineTab,
  })),
);
const VirusScannerTab = lazy(() =>
  import("@/components/VirusScannerTab").then((m) => ({
    default: m.VirusScannerTab,
  })),
);
const MaintenanceLogsTab = lazy(() =>
  import("@/components/MaintenanceLogsTab").then((m) => ({
    default: m.MaintenanceLogsTab,
  })),
);

type TabId = "storage" | "junk" | "rar" | "scan" | "logs";

export interface PrefillTarget {
  path: string;
  kind?: "file" | "folder";
  seq: number;
}

const TABS: { id: TabId; label: string; icon: typeof HardDrive }[] = [
  { id: "storage", label: "Storage & Apps", icon: HardDrive },
  { id: "junk", label: "Junk Cleaner", icon: Sparkles },
  { id: "rar", label: "RAR Extract & Combine", icon: Archive },
  { id: "scan", label: "Virus Scanner", icon: ShieldCheck },
  { id: "logs", label: "Maintenance Logs", icon: ScrollText },
];

function TabLoadingFallback() {
  return (
    <div className="flex items-center justify-center gap-2 rounded-lg border border-[#252B37] bg-[#151922] py-16 text-xs text-slate-400">
      <Loader2 className="h-4 w-4 animate-spin text-blue-400" />
      Loading workspace module...
    </div>
  );
}

/**
 * App renders the DiskForge local PC workbench. Tabs are lazy-loaded on first visit
 * and kept mounted afterward so switching tabs preserves scan results and inputs.
 */
function App() {
  const [activeTab, setActiveTab] = useState<TabId>("storage");
  const [visitedTabs, setVisitedTabs] = useState<Record<TabId, boolean>>({
    storage: true,
    junk: false,
    rar: false,
    scan: false,
    logs: false,
  });
  const [backendOnline, setBackendOnline] = useState<boolean | null>(null);
  const [sysInfo, setSysInfo] = useState<SystemInfo | null>(null);
  const [prefillExtract, setPrefillExtract] = useState<PrefillTarget | null>(
    null,
  );
  const [prefillScan, setPrefillScan] = useState<PrefillTarget | null>(null);
  const seqRef = useRef(0);
  const connectAbortRef = useRef<AbortController | null>(null);

  const connectBackend = useCallback(async () => {
    connectAbortRef.current?.abort();
    const controller = new AbortController();
    connectAbortRef.current = controller;

    setBackendOnline(null);
    try {
      await checkBackendHealth(controller.signal);
      setBackendOnline(true);
      try {
        const info = await fetchSystemInfo(controller.signal);
        setSysInfo(info);
      } catch (infoErr) {
        if (!isAbortError(infoErr)) {
          // Health check succeeded; keep online state even if system info failed
        }
      }
    } catch (err) {
      if (isAbortError(err)) return;
      setBackendOnline(false);
    }
  }, []);

  useEffect(() => {
    void connectBackend();
    return () => connectAbortRef.current?.abort();
  }, [connectBackend]);

  const selectTab = useCallback((tabId: TabId) => {
    setActiveTab(tabId);
    setVisitedTabs((prev) => (prev[tabId] ? prev : { ...prev, [tabId]: true }));
  }, []);

  const handleJumpToExtract = useCallback(
    (dirPath: string) => {
      seqRef.current += 1;
      setPrefillExtract({ path: dirPath, kind: "folder", seq: seqRef.current });
      selectTab("rar");
    },
    [selectTab],
  );

  const handleJumpToScan = useCallback(
    (targetPath: string, kind: "file" | "folder" = "file") => {
      seqRef.current += 1;
      setPrefillScan({ path: targetPath, kind, seq: seqRef.current });
      selectTab("scan");
    },
    [selectTab],
  );

  return (
    <div className="min-h-screen bg-[#0E1116] text-slate-100 antialiased">
      <Toaster theme="dark" position="top-right" richColors />

      <header className="border-b border-[#252B37] bg-[#151922]">
        <div className="mx-auto flex max-w-7xl flex-col justify-between gap-4 px-4 py-4 sm:px-6 lg:flex-row lg:items-center">
          <div>
            <h1 className="text-lg font-semibold tracking-tight text-white">
              DiskForge
            </h1>
            <p className="text-xs text-slate-400">
              Local PC storage analyzer, smart junk cleaner, multi-RAR extractor, and Defender scanner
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
                  ? "Local backend online"
                  : backendOnline === false
                    ? "Backend offline"
                    : "Connecting..."}
              </span>
              {backendOnline === false && (
                <button
                  type="button"
                  onClick={() => void connectBackend()}
                  className="ml-1 inline-flex items-center gap-1 rounded border border-[#252B37] px-1.5 py-0.5 text-[11px] text-slate-300 hover:bg-[#151922] hover:text-white"
                  title="Retry backend connection"
                >
                  <RefreshCw className="h-3 w-3" />
                  Retry
                </button>
              )}
            </div>
          </div>
        </div>

        <nav
          role="tablist"
          aria-label="DiskForge modules"
          className="mx-auto flex max-w-7xl gap-1 overflow-x-auto px-4 sm:px-6"
        >
          {TABS.map((tab) => {
            const Icon = tab.icon;
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                role="tab"
                type="button"
                aria-selected={active}
                onClick={() => selectTab(tab.id)}
                className={`flex shrink-0 items-center gap-2 border-b-2 px-4 py-2.5 text-sm font-medium transition ${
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

      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        <div
          role="tabpanel"
          hidden={activeTab !== "storage"}
          className={activeTab === "storage" ? "block" : "hidden"}
        >
          {visitedTabs.storage && (
            <ErrorBoundary fallbackTitle="Storage Analyzer error">
              <Suspense fallback={<TabLoadingFallback />}>
                <StorageAnalyzerTab
                  drives={sysInfo?.drives}
                  onExtractFolder={handleJumpToExtract}
                  onScanPath={handleJumpToScan}
                />
              </Suspense>
            </ErrorBoundary>
          )}
        </div>

        <div
          role="tabpanel"
          hidden={activeTab !== "junk"}
          className={activeTab === "junk" ? "block" : "hidden"}
        >
          {visitedTabs.junk && (
            <ErrorBoundary fallbackTitle="Junk Cleaner error">
              <Suspense fallback={<TabLoadingFallback />}>
                <JunkCleanerTab />
              </Suspense>
            </ErrorBoundary>
          )}
        </div>

        <div
          role="tabpanel"
          hidden={activeTab !== "rar"}
          className={activeTab === "rar" ? "block" : "hidden"}
        >
          {visitedTabs.rar && (
            <ErrorBoundary fallbackTitle="RAR Extract & Combine error">
              <Suspense fallback={<TabLoadingFallback />}>
                <RarPipelineTab prefillTarget={prefillExtract} />
              </Suspense>
            </ErrorBoundary>
          )}
        </div>

        <div
          role="tabpanel"
          hidden={activeTab !== "scan"}
          className={activeTab === "scan" ? "block" : "hidden"}
        >
          {visitedTabs.scan && (
            <ErrorBoundary fallbackTitle="Virus Scanner error">
              <Suspense fallback={<TabLoadingFallback />}>
                <VirusScannerTab prefillTarget={prefillScan} />
              </Suspense>
            </ErrorBoundary>
          )}
        </div>

        <div
          role="tabpanel"
          hidden={activeTab !== "logs"}
          className={activeTab === "logs" ? "block" : "hidden"}
        >
          {visitedTabs.logs && (
            <ErrorBoundary fallbackTitle="Maintenance Logs error">
              <Suspense fallback={<TabLoadingFallback />}>
                <MaintenanceLogsTab />
              </Suspense>
            </ErrorBoundary>
          )}
        </div>
      </main>
    </div>
  );
}

export default App;
