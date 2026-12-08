import type { UserError } from "../../lib/types.js";
import type {
  PerformancePlan,
  PerformanceReport,
  PerformanceSnapshot,
} from "./engine.js";

export interface PerformanceStartResult {
  runId?: string;
  snapshot?: PerformanceSnapshot;
  error?: UserError;
}

export interface PerformanceSnapshotResult {
  snapshot?: PerformanceSnapshot;
  error?: UserError;
}

export interface PerformanceStopResult {
  stopped: boolean;
  error?: UserError;
}

export interface PerformanceReportResult {
  report?: PerformanceReport;
  error?: UserError;
}

interface PerformanceBridgeAPI {
  StartPerformanceRun(input: {
    plan: PerformancePlan;
  }): Promise<PerformanceStartResult>;
  GetPerformanceSnapshot(input: {
    runId: string;
  }): Promise<PerformanceSnapshotResult>;
  StopPerformanceRun(input: {
    runId: string;
  }): Promise<PerformanceStopResult>;
  GetPerformanceReport(input: {
    runId: string;
  }): Promise<PerformanceReportResult>;
}

function performanceBridge(): PerformanceBridgeAPI | undefined {
  return window.canbridge?.Bridge as unknown as
    | PerformanceBridgeAPI
    | undefined;
}

function unavailable(): UserError {
  return {
    code: "backend_unavailable",
    title: "Performance engine unavailable",
    message: "The native performance engine is not available in this runtime.",
    hint: "Open the Performance Lab in the Validex desktop application.",
  };
}

export const performanceService = {
  async start(plan: PerformancePlan): Promise<PerformanceStartResult> {
    const bridge = performanceBridge();
    if (!bridge?.StartPerformanceRun) return { error: unavailable() };
    return bridge.StartPerformanceRun({ plan });
  },

  async snapshot(runId: string): Promise<PerformanceSnapshotResult> {
    const bridge = performanceBridge();
    if (!bridge?.GetPerformanceSnapshot) return { error: unavailable() };
    return bridge.GetPerformanceSnapshot({ runId });
  },

  async stop(runId: string): Promise<PerformanceStopResult> {
    const bridge = performanceBridge();
    if (!bridge?.StopPerformanceRun) {
      return { stopped: false, error: unavailable() };
    }
    return bridge.StopPerformanceRun({ runId });
  },

  async report(runId: string): Promise<PerformanceReportResult> {
    const bridge = performanceBridge();
    if (!bridge?.GetPerformanceReport) return { error: unavailable() };
    return bridge.GetPerformanceReport({ runId });
  },
};
