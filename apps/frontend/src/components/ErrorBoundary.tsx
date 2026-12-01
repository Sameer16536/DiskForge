import { Component, type ErrorInfo, type ReactNode } from "react";

interface ErrorBoundaryProps {
  fallbackTitle?: string;
  children: ReactNode;
}

interface ErrorBoundaryState {
  error: Error | null;
}

/**
 * ErrorBoundary catches unexpected rendering errors in a subtree so a single tab or
 * malformed local payload never blanks out the entire DiskForge workbench.
 */
export class ErrorBoundary extends Component<
  ErrorBoundaryProps,
  ErrorBoundaryState
> {
  state: ErrorBoundaryState = { error: null };

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("UI ErrorBoundary caught:", error, info);
  }

  render() {
    if (this.state.error) {
      return (
        <div
          role="alert"
          className="rounded-lg border border-red-500/40 bg-red-500/10 p-5 text-sm text-red-200"
        >
          <div className="font-semibold">
            {this.props.fallbackTitle ?? "Something went wrong"}
          </div>
          <p className="mt-1 text-xs text-red-300/80">
            {this.state.error.message}
          </p>
          <button
            type="button"
            onClick={() => this.setState({ error: null })}
            className="mt-3 rounded-md border border-red-400/40 bg-red-500/15 px-3 py-1.5 text-xs font-medium text-red-100 transition hover:bg-red-500/25"
          >
            Try again
          </button>
        </div>
      );
    }

    return this.props.children;
  }
}
