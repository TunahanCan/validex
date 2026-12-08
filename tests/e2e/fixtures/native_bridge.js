(() => {
  "use strict";

  const clone = (value) =>
    value === undefined ? undefined : JSON.parse(JSON.stringify(value));
  const now = () => new Date().toISOString();
  const userError = (code, title, message, hint = "") => ({
    code,
    title,
    message,
    ...(hint ? { hint } : {}),
  });

  const richResponse = (input = {}) => {
    const requestId = input.id || "request-e2e";
    const url = input.url || "https://api.example.test/orders";
    return {
      requestId,
      statusCode: 200,
      status: "OK",
      durationMs: 42,
      sizeBytes: 156,
      contentType: "application/json; charset=utf-8",
      protocol: "HTTP/2",
      remoteAddr: "203.0.113.10:443",
      tls: "TLS 1.3",
      traceId: "trace-e2e-42",
      headers: {
        "content-type": ["application/json; charset=utf-8"],
        "cache-control": ["no-store"],
        "x-request-id": ["trace-e2e-42"],
        "set-cookie": [
          "session=e2e; Path=/; HttpOnly; Secure",
        ],
      },
      cookies: [
        {
          name: "session",
          value: "e2e",
          path: "/",
          domain: "api.example.test",
          httpOnly: true,
          secure: true,
        },
      ],
      body:
        '{"order":{"id":"order-42","status":"READY"},"items":[{"sku":"SKU-1","quantity":2}]}',
      rawBody:
        'HTTP/2 200 OK\r\ncontent-type: application/json; charset=utf-8\r\nx-request-id: trace-e2e-42\r\n\r\n{"order":{"id":"order-42","status":"READY"},"items":[{"sku":"SKU-1","quantity":2}]}',
      bodyEncoding: "utf8",
      timeline: [
        {
          id: "dns",
          label: "DNS",
          durationMs: 5,
          percent: 12,
          description: "Resolved api.example.test",
        },
        {
          id: "connect",
          label: "Connect",
          durationMs: 10,
          percent: 24,
          description: "TLS connection",
        },
        {
          id: "server",
          label: "Server",
          durationMs: 27,
          percent: 64,
          description: "Waiting for response",
        },
      ],
      resolvedUrl: url,
      contract: {
        available: true,
        ok: true,
        truncated: false,
        method: input.method || "GET",
        path: "/orders",
        findings: [],
      },
    };
  };

  const initialMock = () => ({
    state: {
      running: false,
      host: "127.0.0.1",
      port: 0,
      baseUrl: "",
      routeCount: 0,
      enabledCount: 0,
      hitCount: 0,
      totalHits: 0,
    },
    routes: [],
    hits: [],
    canceled: false,
  });

  const collectionStorageKey = "validex.e2e.collectionData";
  const readCollectionData = () => {
    try {
      return sessionStorage.getItem(collectionStorageKey) || "";
    } catch {
      return "";
    }
  };
  const writeCollectionData = (data) => {
    try {
      sessionStorage.setItem(collectionStorageKey, String(data));
    } catch {
      // The in-memory value remains available when storage is unavailable.
    }
  };

  const initialWebhook = () => ({
    running: false,
    port: 0,
    url: "",
    totalCount: 0,
    events: [],
  });

  const state = {
    calls: [],
    clipboard: "",
    collectionData: readCollectionData(),
    overrides: {},
    deferredNames: new Set(),
    deferredCounts: new Map(),
    pending: new Map(),
    mock: initialMock(),
    webhook: initialWebhook(),
    performance: {
      runId: "perf-e2e-1",
      plan: null,
      status: "completed",
    },
    dataDirectory: {
      path: "/tmp/validex-e2e-data",
      configured: true,
      portable: false,
      environmentsJson: "",
      settingsJson: "",
    },
  };

  const performanceMetricGroup = () => ({
    requests: 3,
    wireRequests: 4,
    reusedConnections: 2,
    successful: 2,
    failed: 1,
    checks: 3,
    failedChecks: 1,
    bytesSent: 180,
    bytesReceived: 960,
    latency: {
      all: { count: 3, minMs: 18, maxMs: 42, meanMs: 28, p50Ms: 24, p90Ms: 42, p95Ms: 42, p99Ms: 42 },
      success: { count: 2, minMs: 18, maxMs: 24, meanMs: 21, p50Ms: 18, p90Ms: 24, p95Ms: 24, p99Ms: 24 },
      failure: { count: 1, minMs: 42, maxMs: 42, meanMs: 42, p50Ms: 42, p90Ms: 42, p95Ms: 42, p99Ms: 42 },
    },
  });

  const performanceLatency = (count, mean, p95 = mean) => ({
    count,
    minMs: count ? mean : 0,
    maxMs: count ? p95 : 0,
    meanMs: count ? mean : 0,
    p50Ms: count ? mean : 0,
    p90Ms: count ? p95 : 0,
    p95Ms: count ? p95 : 0,
    p99Ms: count ? p95 : 0,
  });

  // Keep the browser fixture aligned with the native report boundary. Report
  // plans never echo request material: scalar data is replaced, while URL
  // structure is retained with one-way hashes for path components.
  const performanceSHA256 = (value) => {
    const bytes = new TextEncoder().encode(String(value));
    const constants = [
      0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5,
      0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
      0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
      0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
      0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc,
      0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
      0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7,
      0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
      0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
      0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
      0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3,
      0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
      0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5,
      0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
      0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
      0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
    ];
    const state = [
      0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
      0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
    ];
    const length = Math.ceil((bytes.length + 9) / 64) * 64;
    const input = new Uint8Array(length);
    input.set(bytes);
    input[bytes.length] = 0x80;
    const view = new DataView(input.buffer);
    const bitLength = bytes.length * 8;
    view.setUint32(length - 8, Math.floor(bitLength / 0x100000000), false);
    view.setUint32(length - 4, bitLength >>> 0, false);
    const rotate = (word, bits) => (word >>> bits) | (word << (32 - bits));
    const words = new Uint32Array(64);
    for (let offset = 0; offset < input.length; offset += 64) {
      for (let index = 0; index < 16; index += 1) {
        words[index] = view.getUint32(offset + index * 4, false);
      }
      for (let index = 16; index < 64; index += 1) {
        const left = words[index - 15];
        const right = words[index - 2];
        const sigma0 = rotate(left, 7) ^ rotate(left, 18) ^ (left >>> 3);
        const sigma1 = rotate(right, 17) ^ rotate(right, 19) ^ (right >>> 10);
        words[index] = (words[index - 16] + sigma0 + words[index - 7] + sigma1) >>> 0;
      }
      let [a, b, c, d, e, f, g, h] = state;
      for (let index = 0; index < 64; index += 1) {
        const sum1 = rotate(e, 6) ^ rotate(e, 11) ^ rotate(e, 25);
        const choice = (e & f) ^ (~e & g);
        const first = (h + sum1 + choice + constants[index] + words[index]) >>> 0;
        const sum0 = rotate(a, 2) ^ rotate(a, 13) ^ rotate(a, 22);
        const majority = (a & b) ^ (a & c) ^ (b & c);
        const second = (sum0 + majority) >>> 0;
        h = g;
        g = f;
        f = e;
        e = (d + first) >>> 0;
        d = c;
        c = b;
        b = a;
        a = (first + second) >>> 0;
      }
      state[0] = (state[0] + a) >>> 0;
      state[1] = (state[1] + b) >>> 0;
      state[2] = (state[2] + c) >>> 0;
      state[3] = (state[3] + d) >>> 0;
      state[4] = (state[4] + e) >>> 0;
      state[5] = (state[5] + f) >>> 0;
      state[6] = (state[6] + g) >>> 0;
      state[7] = (state[7] + h) >>> 0;
    }
    return state.map((word) => word.toString(16).padStart(8, "0")).join("");
  };

  const performanceProtectedValue = (value, fingerprint = false) =>
    fingerprint
      ? `[SHA256:${performanceSHA256(String(value))}]`
      : "[REDACTED]";

  const performanceProtectedValues = (values) => values === undefined
    ? undefined
    : Object.fromEntries(
        Object.keys(values).map((key) => [key, "[REDACTED]"]),
      );

  const performanceProtectedURL = (raw) => {
    try {
      const target = new URL(raw);
      if (target.username || target.password) {
        const userInfo = target.username + (target.password ? `:${target.password}` : "");
        target.username = performanceProtectedValue(userInfo, true);
        target.password = "";
      }
      target.pathname = target.pathname
        .split("/")
        .map((segment) => segment ? performanceProtectedValue(segment, true) : "")
        .join("/");
      const query = [...target.searchParams.entries()];
      target.search = "";
      for (const [key] of query) target.searchParams.append(key, "[REDACTED]");
      if (target.hash) {
        target.hash = performanceProtectedValue(target.hash.slice(1), true);
      }
      return target.toString()
        .replaceAll("[SHA256:", "%5BSHA256:")
        .replaceAll("]", "%5D");
    } catch {
      return performanceProtectedValue(raw, true);
    }
  };

  const performanceProtectedSteps = (steps) => steps?.map((step) => ({
    ...clone(step),
    variables: performanceProtectedValues(step.variables),
    tags: performanceProtectedValues(step.tags),
    request: {
      ...clone(step.request),
      url: performanceProtectedURL(step.request.url),
      ...(step.request.body ? { body: "[REDACTED]" } : {}),
      headers: (step.request.headers || []).map((header) => ({
        ...header,
        value: "[REDACTED]",
      })),
    },
    assertions: (step.assertions || []).map((assertion) => ({
      ...clone(assertion),
      ...(["status", "duration_ms"].includes(assertion.target)
        ? {}
        : { expected: "[REDACTED]" }),
    })),
    extractors: (step.extractors || []).map((extractor) => ({
      ...clone(extractor),
      ...(extractor.default === undefined ? {} : { default: "[REDACTED]" }),
    })),
  }));

  const performanceProtectedPlan = (plan) => ({
    ...clone(plan),
    variables: performanceProtectedValues(plan?.variables),
    tags: performanceProtectedValues(plan?.tags),
    dataFeeder: plan?.dataFeeder
      ? {
          ...clone(plan.dataFeeder),
          rows: plan.dataFeeder.rows.map(performanceProtectedValues),
        }
      : undefined,
    setup: performanceProtectedSteps(plan?.setup),
    scenario: {
      ...clone(plan?.scenario),
      steps: performanceProtectedSteps(plan?.scenario?.steps),
    },
    teardown: performanceProtectedSteps(plan?.teardown),
    thresholds: (plan?.thresholds || []).map((threshold) => ({
      ...clone(threshold),
      ...(threshold.scope?.tagKey
        ? {
            scope: {
              ...threshold.scope,
              tagValue: performanceProtectedValue(threshold.scope.tagValue, true),
            },
          }
        : {}),
    })),
  });

  const performanceThresholdResults = () =>
    (state.performance.plan?.thresholds || []).map((threshold) => {
      const reported = clone(threshold);
      if (reported.scope?.tagKey) {
        reported.scope.tagValue = performanceProtectedValue(
          reported.scope.tagValue,
          true,
        );
      }
      if (threshold.scope?.stepId === "missing-step") {
        return {
          threshold: reported,
          actual: 0,
          passed: false,
          error: "threshold scope matched no requests",
        };
      }
      const actual = {
        latency_p95_ms: 42,
        error_rate: 1 / 3,
        dropped_iterations: 0,
      }[threshold.metric] ?? 1;
      const passed = {
        lt: actual < threshold.value,
        lte: actual <= threshold.value,
        gt: actual > threshold.value,
        gte: actual >= threshold.value,
        eq: actual === threshold.value,
      }[threshold.operator] ?? false;
      return { threshold: reported, actual, passed };
    });

  const performanceSnapshot = (status = state.performance.status) => {
    const startedAt = "2026-09-23T10:00:00.000Z";
    const requestMetrics = performanceMetricGroup();
    return {
      runId: state.performance.runId,
      status,
      name: state.performance.plan?.name || "E2E load test",
      fingerprint: "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789",
      executionFingerprint: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
      startedAt,
      ...(status === "running" ? {} : { finishedAt: "2026-09-23T10:00:01.000Z" }),
      elapsedMs: status === "running" ? 250 : 1000,
      stage: {
        index: 0,
        name: "steady",
        model: "constant-vus",
        startedAt,
        elapsedMs: status === "running" ? 250 : 1000,
        offered: 3,
        completed: status === "running" ? 1 : 3,
        dropped: 0,
      },
      metrics: {
        offeredIterations: 3,
        startedIterations: 3,
        completedIterations: status === "running" ? 1 : 3,
        droppedIterations: 0,
        successfulIterations: 2,
        failedIterations: 1,
        loadDurationMs: 1000,
        offerDurationMs: 1000,
        offeredRate: 3,
        achievedRate: 3,
        requestRate: 3,
        maxActiveVUs: 2,
        maxInFlightRequests: 2,
        schedulingDelay: performanceLatency(3, 0.4, 0.8),
        timings: {
          dns: performanceLatency(1, 2),
          connect: performanceLatency(2, 4, 5),
          tls: performanceLatency(1, 6),
          write: performanceLatency(4, 0.5, 0.8),
          ttfb: performanceLatency(4, 17, 26),
          download: performanceLatency(4, 3, 5),
        },
        requests: requestMetrics,
        lifecycle: {
          setup: { ...performanceMetricGroup(), requests: 0, wireRequests: 0, reusedConnections: 0, successful: 0, failed: 0, checks: 0, failedChecks: 0, bytesSent: 0, bytesReceived: 0, latency: { all: performanceLatency(0, 0), success: performanceLatency(0, 0), failure: performanceLatency(0, 0) } },
          teardown: { ...performanceMetricGroup(), requests: 0, wireRequests: 0, reusedConnections: 0, successful: 0, failed: 0, checks: 0, failedChecks: 0, bytesSent: 0, bytesReceived: 0, latency: { all: performanceLatency(0, 0), success: performanceLatency(0, 0), failure: performanceLatency(0, 0) } },
        },
        byStatus: { "200": requestMetrics },
        byStage: { "0": requestMetrics },
      },
      buckets: [{
        startUnixMs: 1790157600000,
        widthMs: 1000,
        offeredIterations: 3,
        startedIterations: 3,
        completedIterations: 3,
        droppedIterations: 0,
        successfulIterations: 2,
        failedIterations: 1,
        requests: requestMetrics,
      }],
      samples: [{
        iteration: 1,
        vu: 1,
        stageIndex: 0,
        stageName: "steady",
        stepId: "request",
        stepName: "Request",
        startedUnixMs: 1790157600000,
        durationMs: 24,
        schedulingDelayMs: 0.4,
        wireRequests: 2,
        reusedConnections: 1,
        timing: { dnsMs: 2, connectMs: 4, tlsMs: 6, writeMs: 0.5, ttfbMs: 17, downloadMs: 3 },
        statusCode: 200,
        success: true,
        workerIndex: 0,
      }],
      thresholds: performanceThresholdResults(),
      generator: {
        scope: "process",
        capturedUnixMs: 1790157601000,
        workerCount: 1,
        goroutines: 18,
        heapAllocBytes: 4194304,
        heapInUseBytes: 6291456,
        sysBytes: 12582912,
        numGc: 3,
      },
    };
  };

  const enqueuePending = (method, pending) => {
    const queue = state.pending.get(method) || [];
    queue.push(pending);
    state.pending.set(method, queue);
  };

  const takePending = (method, predicate = () => true) => {
    const queue = state.pending.get(method) || [];
    const index = queue.findIndex(predicate);
    if (index < 0) return undefined;
    const [pending] = queue.splice(index, 1);
    if (queue.length === 0) state.pending.delete(method);
    else state.pending.set(method, queue);
    return pending;
  };

  const pendingMatches = (candidate, selector) => {
    if (selector === undefined) return true;
    if (
      selector !== null &&
      typeof selector === "object" &&
      !Array.isArray(selector)
    ) {
      return Object.entries(selector).every(
        ([key, value]) => candidate.input?.[key] === value,
      );
    }
    return (
      candidate.input?.operationId === selector ||
      candidate.input?.id === selector
    );
  };

  const record = (method, input) => {
    state.calls.push({
      method,
      input: clone(input),
      at: now(),
    });
  };

  const configuredValue = async (method, input, fallback) => {
    const deferredCount = state.deferredCounts.get(method) || 0;
    if (deferredCount > 0) {
      if (deferredCount === 1) state.deferredCounts.delete(method);
      else state.deferredCounts.set(method, deferredCount - 1);
      return new Promise((resolve, reject) => {
        enqueuePending(method, { resolve, reject, input: clone(input) });
      });
    }
    if (state.deferredNames.has(method)) {
      return new Promise((resolve, reject) => {
        enqueuePending(method, { resolve, reject, input: clone(input) });
      });
    }
    if (!Object.prototype.hasOwnProperty.call(state.overrides, method)) {
      return clone(typeof fallback === "function" ? fallback() : fallback);
    }
    let value = state.overrides[method];
    if (Array.isArray(value)) {
      value = value.length > 1 ? value.shift() : value[0];
    }
    if (
      value &&
      typeof value === "object" &&
      Object.prototype.hasOwnProperty.call(value, "__delayMs")
    ) {
      const delay = Number(value.__delayMs) || 0;
      const delayedValue = value.value;
      await new Promise((resolve) => setTimeout(resolve, delay));
      return clone(delayedValue);
    }
    if (value && typeof value === "object" && value.__reject) {
      throw new Error(String(value.__reject));
    }
    return clone(value);
  };

  const call = async (method, input, fallback) => {
    record(method, input);
    return configuredValue(method, input, fallback);
  };

  const bootstrap = {
    appVersion: "2.0.0-e2e",
    workspaceId: "validex-e2e",
    workspaceName: "Validex E2E Workspace",
    environments: [
      { id: "none", name: "No Environment", variables: {} },
      {
        id: "local",
        name: "Local",
        variables: { baseUrl: "http://localhost:8080" },
      },
    ],
    collections: [],
    history: [],
    recentUrls: [],
    onboardingSteps: [],
  };

  const bridge = {
    Bootstrap: () => call("Bootstrap", undefined, bootstrap),
    LoadCollectionLibrary: () =>
      call("LoadCollectionLibrary", undefined, () => ({
        data: state.collectionData,
        found: state.collectionData !== "",
      })),
    SaveCollectionLibrary: async (data) => {
      record("SaveCollectionLibrary", data);
      const controlled =
        state.deferredNames.has("SaveCollectionLibrary") ||
        Object.prototype.hasOwnProperty.call(
          state.overrides,
          "SaveCollectionLibrary",
        );
      const result = controlled
        ? await configuredValue(
            "SaveCollectionLibrary",
            data,
            { saved: true },
          )
        : { saved: true };
      if (result?.saved && !result.error) {
        state.collectionData = String(data);
        writeCollectionData(state.collectionData);
      }
      return result;
    },
    ImportCollectionFile: () =>
      call("ImportCollectionFile", undefined, {
        data: "",
        path: "",
        canceled: true,
      }),
    ExportCollectionFile: (input) =>
      call("ExportCollectionFile", input, {
        exported: true,
        path: `/fixtures/${input?.suggestedName || "collection.json"}`,
        canceled: false,
      }),
    SendRequest: (input) =>
      call("SendRequest", input, () => ({ response: richResponse(input) })),
    CancelRequest: async (requestID) => {
      record("CancelRequest", requestID);
      const configured =
        (state.deferredCounts.get("CancelRequest") || 0) > 0 ||
        state.deferredNames.has("CancelRequest") ||
        Object.prototype.hasOwnProperty.call(
          state.overrides,
          "CancelRequest",
        );
      if (
        configured &&
        !(await configuredValue("CancelRequest", requestID, true))
      ) {
        return false;
      }
      const pending = takePending(
        "SendRequest",
        (candidate) => candidate.input?.id === requestID,
      );
      if (!pending) return false;
      state.deferredNames.delete("SendRequest");
      pending.resolve({
        error: userError(
          "request_canceled",
          "Request canceled",
          "The active request was canceled.",
        ),
      });
      return true;
    },
    ImportOpenAPI: () =>
      call("ImportOpenAPI", undefined, {
        specId: "orders-api",
        path: "/fixtures/orders.openapi.yaml",
        title: "Orders API",
        version: "1.0.0",
        baseUrl: "https://api.example.test",
        endpoints: [
          {
            id: "listOrders",
            method: "GET",
            path: "/orders",
            summary: "List orders",
            tags: ["Orders"],
          },
          {
            id: "createOrder",
            method: "POST",
            path: "/orders",
            summary: "Create order",
            tags: ["Orders"],
          },
        ],
        canceled: false,
      }),
    ValidateOpenAPIResponse: (input) =>
      call("ValidateOpenAPIResponse", input, {
        available: true,
        ok: true,
        truncated: false,
        method: input.method,
        path: input.path,
        findings: [],
      }),
    GetMockServer: () =>
      call("GetMockServer", undefined, () => state.mock),
    UpdateMockRoutes: async (routes) => {
      record("UpdateMockRoutes", routes);
      if (Object.prototype.hasOwnProperty.call(state.overrides, "UpdateMockRoutes")) {
        return configuredValue("UpdateMockRoutes", routes, state.mock);
      }
      state.mock.routes = clone(routes);
      state.mock.state.routeCount = routes.length;
      state.mock.state.enabledCount = routes.filter((route) => route.enabled).length;
      return clone(state.mock);
    },
    StartMockServer: async (input) => {
      record("StartMockServer", input);
      if (Object.prototype.hasOwnProperty.call(state.overrides, "StartMockServer")) {
        return configuredValue("StartMockServer", input, state.mock);
      }
      state.mock.state.running = true;
      state.mock.state.port = input.port || 43117;
      state.mock.state.baseUrl = `http://127.0.0.1:${state.mock.state.port}`;
      state.mock.state.startedAt = now();
      return clone(state.mock);
    },
    StopMockServer: async () => {
      record("StopMockServer", undefined);
      if (Object.prototype.hasOwnProperty.call(state.overrides, "StopMockServer")) {
        return configuredValue("StopMockServer", undefined, state.mock);
      }
      state.mock.state.running = false;
      state.mock.state.baseUrl = "";
      state.mock.state.startedAt = undefined;
      return clone(state.mock);
    },
    ClearMockHits: async () => {
      record("ClearMockHits", undefined);
      state.mock.hits = [];
      state.mock.state.hitCount = 0;
      state.mock.state.totalHits = 0;
      return clone(state.mock);
    },
    ImportMockOpenAPI: async () => {
      record("ImportMockOpenAPI", undefined);
      if (Object.prototype.hasOwnProperty.call(state.overrides, "ImportMockOpenAPI")) {
        return configuredValue("ImportMockOpenAPI", undefined, state.mock);
      }
      state.mock.routes = [
        {
          id: "openapi-list-orders",
          method: "GET",
          path: "/orders",
          status: 200,
          headers: { "Content-Type": "application/json" },
          body: '{"items":[]}',
          delayMs: 0,
          enabled: true,
        },
        {
          id: "openapi-order",
          method: "GET",
          path: "/orders/{id}",
          status: 200,
          headers: { "Content-Type": "application/json" },
          body: '{"id":"order-42"}',
          delayMs: 0,
          enabled: true,
        },
      ];
      state.mock.state.routeCount = 2;
      state.mock.state.enabledCount = 2;
      return { ...clone(state.mock), importedPath: "/fixtures/orders.openapi.yaml" };
    },
    RunSSE: (input) =>
      call("RunSSE", input, {
        statusCode: 200,
        headers: { "content-type": ["text/event-stream"] },
        events: [
          {
            event: "order.created",
            id: "evt-1",
            data: '{"id":"order-42"}',
            retryMillis: 1500,
            hasRetry: true,
          },
          {
            event: "heartbeat",
            id: "evt-2",
            data: "alive",
            retryMillis: 0,
            hasRetry: false,
          },
        ],
        durationMs: 85,
      }),
    CancelToolOperation: async (operationID) => {
      record("CancelToolOperation", operationID);
      const configured =
        (state.deferredCounts.get("CancelToolOperation") || 0) > 0 ||
        state.deferredNames.has("CancelToolOperation") ||
        Object.prototype.hasOwnProperty.call(
          state.overrides,
          "CancelToolOperation",
        );
      if (
        configured &&
        !(await configuredValue("CancelToolOperation", operationID, true))
      ) {
        return false;
      }
      for (const method of ["RunSSE", "RunCollection", "AnalyzeNetwork"]) {
        const pending = takePending(
          method,
          (candidate) => candidate.input?.operationId === operationID,
        );
        if (!pending) continue;
        state.deferredNames.delete(method);
        if (method === "RunSSE") {
          pending.resolve({
            statusCode: 0,
            headers: {},
            events: [],
            durationMs: 0,
            error: userError(
              "operation_canceled",
              "Operation canceled",
              "The active operation was canceled.",
            ),
          });
        } else {
          pending.resolve({
            error: userError(
              "operation_canceled",
              "Operation canceled",
              "The active operation was canceled.",
            ),
          });
        }
        return true;
      }
      return false;
    },
    InspectMCP: (input) =>
      call("InspectMCP", input, {
        ok: true,
        transport: input?.transport || "http",
        serverName: "validex-e2e-mcp",
        serverVersion: "2.0.0",
        protocolVersion: "2024-11-05",
        sessionId: "sess-e2e-001",
        durationMs: 14,
        tools: [
          {
            name: "search_orders",
            description: "Search orders by customer status and limit",
            inputSchema: {
              type: "object",
              properties: {
                status: {
                  type: "string",
                  description: "Order lifecycle status",
                  enum: ["pending", "paid", "shipped"],
                },
                limit: {
                  type: "integer",
                  description: "Maximum rows to return",
                  default: 20,
                },
              },
              required: ["status"],
            },
          },
          {
            name: "get_order_detail",
            description: "Fetch full order payload by ID",
            inputSchema: {
              type: "object",
              properties: {
                orderId: { type: "string", description: "Order identifier" },
              },
              required: ["orderId"],
            },
          },
        ],
        resources: [
          {
            uri: "validex://orders/schema.json",
            name: "Order Schema",
            description: "Canonical JSON schema for orders",
            mimeType: "application/json",
          },
        ],
        prompts: [
          {
            name: "triage_order_error",
            description: "Generate structured triage checklist for an order failure",
            arguments: [{ name: "orderId", description: "Order ID", required: true }],
          },
        ],
        transcript: [
          {
            method: "initialize",
            durationMs: 6,
            request: '{"jsonrpc":"2.0","id":1,"method":"initialize"}',
            response: '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05"}}',
          },
          {
            method: "tools/list",
            durationMs: 8,
            request: '{"jsonrpc":"2.0","id":2,"method":"tools/list"}',
            response: '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"search_orders"}]}}',
          },
        ],
      }),
    CallMCP: (input) =>
      call("CallMCP", input, {
        ok: true,
        kind: input?.kind || "tool",
        target: input?.name || input?.uri || "search_orders",
        isError: false,
        durationMs: 9,
        result: {
          content: [
            {
              type: "text",
              text: '{"orders":[{"id":"ord-1042","status":"paid","total":149.90}]}',
            },
          ],
        },
        transcript: [
          {
            method: "tools/call",
            durationMs: 9,
            request: JSON.stringify({
              jsonrpc: "2.0",
              id: 3,
              method: "tools/call",
              params: { name: input?.name || "search_orders", arguments: input?.arguments || {} },
            }),
            response: '{"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"ok"}]}}',
          },
        ],
      }),
    GetWebhookCatcher: () =>
      call("GetWebhookCatcher", undefined, () => state.webhook),
    StartWebhookCatcher: async (input) => {
      record("StartWebhookCatcher", input);
      if (Object.prototype.hasOwnProperty.call(state.overrides, "StartWebhookCatcher")) {
        return configuredValue("StartWebhookCatcher", input, state.webhook);
      }
      state.webhook.running = true;
      state.webhook.port = input?.port || 43222;
      state.webhook.url = `http://127.0.0.1:${state.webhook.port}/webhook`;
      return clone(state.webhook);
    },
    StopWebhookCatcher: async () => {
      record("StopWebhookCatcher", undefined);
      if (Object.prototype.hasOwnProperty.call(state.overrides, "StopWebhookCatcher")) {
        return configuredValue("StopWebhookCatcher", undefined, state.webhook);
      }
      state.webhook.running = false;
      state.webhook.url = "";
      return clone(state.webhook);
    },
    ClearWebhookEvents: async () => {
      record("ClearWebhookEvents", undefined);
      state.webhook.events = [];
      state.webhook.totalCount = 0;
      return clone(state.webhook);
    },
    SendSampleWebhook: async (input) => {
      record("SendSampleWebhook", input);
      if (Object.prototype.hasOwnProperty.call(state.overrides, "SendSampleWebhook")) {
        return configuredValue("SendSampleWebhook", input, {
          ok: true,
        });
      }
      const isGithub = input?.provider === "github";
      const body = isGithub
        ? '{"action":"opened","repository":{"full_name":"validex/core"},"pull_request":{"number":42}}'
        : '{"id":"evt_e2e_101","type":"payment_intent.succeeded","data":{"object":{"amount":4900,"currency":"usd"}}}';
      const event = {
        id: `wh-${state.webhook.totalCount + 1}`,
        receivedAt: now(),
        method: "POST",
        path: isGithub ? "/webhooks/github" : "/webhooks/stripe",
        remoteAddr: "127.0.0.1:50000",
        contentType: "application/json",
        headers: isGithub
          ? {
              "Content-Type": ["application/json"],
              "X-GitHub-Event": ["pull_request"],
              "X-Hub-Signature-256": ["sha256=e2e7f4a2b8c1"],
            }
          : {
              "Content-Type": ["application/json"],
              "Stripe-Signature": ["t=1700000000,v1=e2e7f4a2b8c1"],
            },
        body,
        sizeBytes: body.length,
      };
      state.webhook.events.unshift(event);
      state.webhook.totalCount += 1;
      return {
        ok: true,
        event: clone(event),
      };
    },
    VerifyWebhookHMAC: (input) =>
      call("VerifyWebhookHMAC", input, {
        valid: true,
        algorithm: input?.algorithm || "sha256",
        encoding: input?.encoding || "hex",
        expected: "e2e7f4a2b8c1",
        provided: input?.signature || "t=1700000000,v1=e2e7f4a2b8c1",
        matchedFormat: "stripe",
      }),
    ReplayWebhook: (input) =>
      call("ReplayWebhook", input, () => {
        const count = Number(input?.count) || 1;
        const attempts = Array.from({ length: count }, (_, idx) => ({
          attempt: idx + 1,
          statusCode: 200,
          status: "200 OK",
          durationMs: 11 + idx,
          bodyPreview: '{"received":true,"idempotent":true}',
        }));
        return {
          ok: true,
          targetUrl: input?.targetUrl || "http://127.0.0.1:8080/webhooks",
          count,
          idempotentConsistent: true,
          attempts,
        };
      }),
    VerifyJWT: (input) =>
      call("VerifyJWT", input, {
        status: "verified",
        signatureVerified: true,
        claimsMatched: true,
        algorithm: "RS256",
        keyId: "e2e-key",
        keySource: input.jwksUrl ? "jwks" : "pem",
        findings: ["signature_valid", "expiration_valid"],
      }),
    ComputeCrypto: (input) =>
      call("ComputeCrypto", input, {
        ok: true,
        operation: input?.operation || "hmac-sha256",
        hex: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
        base64: "47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=",
        output: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
      }),
    BuildSafeAIBundle: (input) =>
      call("BuildSafeAIBundle", input, {
        ok: true,
        redactedText: "Authorization: Bearer [REDACTED_JWT]\nX-Api-Key: [REDACTED_SECRET]",
        markdown:
          "# Debug Report\n\n```text\nAuthorization: Bearer [REDACTED_JWT]\nX-Api-Key: [REDACTED_SECRET]\n```",
        totalMasked: 2,
        hits: [
          { category: "jwt", count: 1 },
          { category: "secret", count: 1 },
        ],
      }),
    RunCollection: (input) =>
      call("RunCollection", input, {
        report: {
          name: "E2E collection",
          startedAt: now(),
          durationMs: 64,
          passed: 1,
          failed: 1,
          results: [
            {
              id: "health",
              name: "Health",
              method: "GET",
              url: "https://api.example.test/health",
              statusCode: 200,
              headers: { "content-type": ["application/json"] },
              body: '{"status":"UP"}',
              durationMs: 20,
              assertions: [
                {
                  assertion: {
                    target: "status",
                    operator: "equals",
                    expected: 200,
                  },
                  passed: true,
                  exists: true,
                  actual: 200,
                },
              ],
              passed: true,
            },
            {
              id: "orders",
              name: "Orders",
              method: "GET",
              url: "https://api.example.test/orders",
              statusCode: 500,
              durationMs: 44,
              assertions: [
                {
                  assertion: {
                    target: "status",
                    operator: "equals",
                    expected: 200,
                  },
                  passed: false,
                  exists: true,
                  actual: 500,
                  message: "expected 200",
                },
              ],
              passed: false,
            },
          ],
        },
      }),
    AnalyzeNetwork: (input) =>
      call("AnalyzeNetwork", input, {
        report: {
          inputUrl: input.url,
          dnsLookups: [
            {
              host: "api.example.test",
              ips: ["203.0.113.10", "2001:db8::10"],
              durationMs: 4,
            },
          ],
          hops: [
            {
              url: input.url,
              method: "HEAD",
              statusCode: 301,
              location: "https://api.example.test/v2",
              durationMs: 12,
            },
            {
              url: "https://api.example.test/v2",
              method: "HEAD",
              statusCode: 200,
              durationMs: 18,
            },
          ],
          finalUrl: "https://api.example.test/v2",
          finalStatusCode: 200,
          totalDurationMs: 34,
          usedGetFallback: false,
        },
      }),
    StartPerformanceRun: (input) =>
      call("StartPerformanceRun", input, () => {
        state.performance.plan = clone(input.plan);
        state.performance.status = "running";
        return {
          runId: state.performance.runId,
          snapshot: performanceSnapshot("running"),
        };
      }),
    GetPerformanceSnapshot: (input) =>
      call("GetPerformanceSnapshot", input, () => {
        state.performance.status = "completed";
        return { snapshot: performanceSnapshot("completed") };
      }),
    StopPerformanceRun: (input) =>
      call("StopPerformanceRun", input, () => {
        state.performance.status = "canceled";
        return { stopped: true };
      }),
    GetPerformanceReport: (input) =>
      call("GetPerformanceReport", input, () => ({
        report: {
          ...performanceSnapshot(state.performance.status),
          plan: performanceProtectedPlan(state.performance.plan),
          durationMs: 1000,
        },
      })),
    LintOpenAPI: () =>
      call("LintOpenAPI", undefined, {
        path: "/fixtures/orders.openapi.yaml",
        canceled: false,
        report: {
          issues: [
            {
              code: "operation.summary",
              severity: "warning",
              path: "/paths/~1orders/get",
              message: "Operation summary should be more descriptive.",
              hint: "Use a user-facing summary.",
            },
            {
              code: "response.error",
              severity: "error",
              path: "/paths/~1orders/post/responses",
              message: "An error response is required.",
            },
            {
              code: "document.info",
              severity: "info",
              path: "/info",
              message: "Contact information is recommended.",
            },
          ],
          summary: {
            paths: 1,
            operations: 2,
            total: 3,
            errors: 1,
            warnings: 1,
            infos: 1,
          },
          truncated: false,
        },
      }),
    CheckForUpdates: (input = {}) =>
      call("CheckForUpdates", input, () => ({
        currentVersion: "2.0.0",
        latestVersion: "2.0.0",
        updateAvailable: false,
        publishedAt: now(),
        notes: "",
        platform: "darwin-arm64",
        downloadPage:
          "https://releases.example.test/validex/browse/build/bin",
        canSelfUpdate: true,
        manifestUrl:
          (input && input.manifestUrl) ||
          "https://releases.example.test/validex/raw/build/bin/release.json?at=refs%2Fheads%2Fmaster",
        checkedAt: now(),
      })),
    InstallUpdate: (input = {}) =>
      call("InstallUpdate", input, () => ({
        installed: true,
        version: "2.1.0",
        restartRequired: true,
        restarting: true,
        message: "Validex 2.1.0 verified and staged for restart.",
      })),
    GetDataDirectory: () =>
      call("GetDataDirectory", undefined, () => ({
        path: state.dataDirectory.path,
        configured: state.dataDirectory.configured,
        portable: state.dataDirectory.portable,
        files: [
          "collection-library.json",
          "environments.json",
          "workspace-settings.json",
        ],
      })),
    ChooseDataDirectory: (input = {}) =>
      call("ChooseDataDirectory", input, () => {
        const nextPath =
          input && input.mode === "use-default"
            ? state.dataDirectory.path
            : "/tmp/validex-e2e-custom";
        state.dataDirectory.path = nextPath;
        state.dataDirectory.configured = true;
        if (input && typeof input.environmentsJson === "string") {
          state.dataDirectory.environmentsJson = input.environmentsJson;
        }
        if (input && typeof input.settingsJson === "string") {
          state.dataDirectory.settingsJson = input.settingsJson;
        }
        return {
          path: state.dataDirectory.path,
          configured: true,
          canceled: false,
          loadedExisting: false,
        };
      }),
    OpenDataDirectory: () => call("OpenDataDirectory", undefined, true),
    LoadWorkspaceFiles: () =>
      call("LoadWorkspaceFiles", undefined, () => ({
        path: state.dataDirectory.path,
        configured: state.dataDirectory.configured,
        environmentsJson: state.dataDirectory.environmentsJson,
        settingsJson: state.dataDirectory.settingsJson,
      })),
    SaveWorkspaceFiles: (input = {}) =>
      call("SaveWorkspaceFiles", input, () => {
        if (input && typeof input.environmentsJson === "string") {
          state.dataDirectory.environmentsJson = input.environmentsJson;
        }
        if (input && typeof input.settingsJson === "string") {
          state.dataDirectory.settingsJson = input.settingsJson;
        }
        return {
          saved: true,
          path: state.dataDirectory.path,
        };
      }),
    WriteClipboardText: async (value) => {
      state.clipboard = String(value);
      return true;
    },
  };

  const control = {
    calls: state.calls,
    get clipboard() {
      return state.clipboard;
    },
    get collectionData() {
      return state.collectionData;
    },
    configure(config = {}) {
      if (config.overrides && typeof config.overrides === "object") {
        Object.assign(state.overrides, clone(config.overrides));
      } else {
        Object.assign(state.overrides, clone(config));
      }
      if (typeof config.collectionData === "string") {
        state.collectionData = config.collectionData;
        writeCollectionData(state.collectionData);
      }
      if (config.mock) state.mock = clone(config.mock);
    },
    defer(method) {
      state.deferredNames.add(String(method));
    },
    deferNext(method) {
      const name = String(method);
      state.deferredCounts.set(
        name,
        (state.deferredCounts.get(name) || 0) + 1,
      );
    },
    resolve(method, value, selector) {
      const name = String(method);
      const pending = takePending(
        name,
        (candidate) => pendingMatches(candidate, selector),
      );
      if (!pending) return false;
      state.deferredNames.delete(name);
      pending.resolve(clone(value));
      return true;
    },
    resolveAt(method, index, value) {
      const name = String(method);
      const queue = state.pending.get(name) || [];
      const position = Number(index);
      if (
        !Number.isInteger(position) ||
        position < 0 ||
        position >= queue.length
      ) {
        return false;
      }
      const [pending] = queue.splice(position, 1);
      if (queue.length === 0) state.pending.delete(name);
      else state.pending.set(name, queue);
      state.deferredNames.delete(name);
      pending.resolve(clone(value));
      return true;
    },
    reject(method, message, selector) {
      const name = String(method);
      const pending = takePending(
        name,
        (candidate) => pendingMatches(candidate, selector),
      );
      if (!pending) return false;
      state.deferredNames.delete(name);
      pending.reject(new Error(String(message)));
      return true;
    },
    takeCalls() {
      return state.calls.splice(0, state.calls.length);
    },
    pendingCount(method) {
      return (state.pending.get(String(method)) || []).length;
    },
    pendingInputs(method) {
      return clone(
        (state.pending.get(String(method)) || []).map(
          (pending) => pending.input,
        ),
      );
    },
    reset() {
      state.calls.splice(0, state.calls.length);
      state.clipboard = "";
      state.collectionData = "";
      try {
        sessionStorage.removeItem(collectionStorageKey);
      } catch {
        // Ignore unavailable scenario storage.
      }
      state.overrides = {};
      state.deferredNames.clear();
      state.deferredCounts.clear();
      state.pending.clear();
      state.mock = initialMock();
      state.webhook = initialWebhook();
      state.performance = {
        runId: "perf-e2e-1",
        plan: null,
        status: "completed",
      };
      state.dataDirectory = {
        path: "/tmp/validex-e2e-data",
        configured: true,
        portable: false,
        environmentsJson: "",
        settingsJson: "",
      };
    },
    setMockHit(hit) {
      state.mock.hits = [clone(hit)];
      state.mock.state.hitCount = 1;
      state.mock.state.totalHits += 1;
    },
    setMockLastError(message) {
      const normalized = String(message || "");
      if (normalized) state.mock.state.lastError = normalized;
      else delete state.mock.state.lastError;
    },
  };

  const initial = globalThis.__VALIDEX_E2E_INITIAL__;
  if (initial && typeof initial === "object") control.configure(initial);

  Object.defineProperty(navigator, "clipboard", {
    configurable: true,
    value: {
      async writeText(text) {
        state.clipboard = String(text);
      },
      async readText() {
        return state.clipboard;
      },
    },
  });

  globalThis.__VALIDEX_E2E__ = control;
  globalThis.canbridge = { Bridge: bridge };
})();
