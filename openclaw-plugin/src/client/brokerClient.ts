import { z } from "zod";

const runbooksResponseSchema = z.object({ runbooks: z.array(z.object({ id: z.string() }).passthrough()) }).passthrough();
const executeResponseSchema = z.object({
  job_id: z.string().min(1),
  status: z.string(),
  summary: z.string().optional(),
  request_id: z.string().optional()
}).passthrough();
const jobResponseSchema = z.object({
  id: z.string().min(1),
  runbook_id: z.string(),
  status: z.string()
}).passthrough();

export type BrokerClientOptions = {
  baseUrl: string;
  timeoutMs: number;
  token?: string;
  fetchImpl?: typeof fetch;
};

export class BrokerError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code?: string,
    readonly requestId?: string
  ) {
    super(message);
    this.name = "BrokerError";
  }
}

export class BrokerClient {
  private readonly baseUrl: string;
  private readonly timeoutMs: number;
  private readonly token?: string;
  private readonly fetchImpl: typeof fetch;

  constructor(options: BrokerClientOptions) {
    const url = new URL(options.baseUrl);
    if (url.protocol !== "http:" && url.protocol !== "https:") {
      throw new Error("TeleClaw broker URL must use http or https");
    }
    this.baseUrl = url.toString().replace(/\/$/, "");
    this.timeoutMs = options.timeoutMs;
    this.token = options.token?.trim() || undefined;
    this.fetchImpl = options.fetchImpl ?? fetch;
  }

  async listRunbooks(): Promise<z.infer<typeof runbooksResponseSchema>> {
    return runbooksResponseSchema.parse(await this.request("GET", "/v1/runbooks", undefined, true));
  }

  async runRunbook(payload: { runbook_id: string; input: Record<string, string> }): Promise<z.infer<typeof executeResponseSchema>> {
    return executeResponseSchema.parse(await this.request("POST", "/v1/runbooks/execute", payload, false));
  }

  async getRunbookStatus(jobId: string): Promise<z.infer<typeof jobResponseSchema>> {
    return jobResponseSchema.parse(await this.request("GET", `/v1/jobs/${encodeURIComponent(jobId)}`, undefined, true));
  }

  private async request(method: string, path: string, body: unknown, retrySafe: boolean): Promise<unknown> {
    const attempts = retrySafe ? 2 : 1;
    let lastError: unknown;
    for (let attempt = 0; attempt < attempts; attempt += 1) {
      try {
        return await this.requestOnce(method, path, body);
      } catch (error) {
        lastError = error;
        if (error instanceof BrokerError && error.status < 500) {
          throw error;
        }
        if (attempt + 1 < attempts) {
          await new Promise((resolve) => setTimeout(resolve, 100));
        }
      }
    }
    throw lastError;
  }

  private async requestOnce(method: string, path: string, body?: unknown): Promise<unknown> {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), this.timeoutMs);
    try {
      const headers: Record<string, string> = { Accept: "application/json" };
      if (body !== undefined) {
        headers["Content-Type"] = "application/json";
      }
      if (this.token) {
        headers.Authorization = `Bearer ${this.token}`;
      }
      const res = await this.fetchImpl(`${this.baseUrl}${path}`, {
        method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
        signal: controller.signal
      });
      const data = await res.json().catch(() => ({})) as Record<string, any>;
      if (!res.ok) {
        const detail = typeof data.error === "object" ? data.error : {};
        const code = typeof detail.code === "string" ? detail.code : undefined;
        const requestId = typeof detail.request_id === "string" ? detail.request_id : undefined;
        const brokerMessage = typeof detail.message === "string" ? detail.message : undefined;
        throw new BrokerError(this.errorMessage(res.status, brokerMessage), res.status, code, requestId);
      }
      return data;
    } catch (error) {
      if (error instanceof BrokerError) {
        throw error;
      }
      if (error instanceof Error && error.name === "AbortError") {
        throw new Error(`TeleClaw broker request timed out after ${this.timeoutMs}ms`);
      }
      throw error;
    } finally {
      clearTimeout(timeout);
    }
  }

  private errorMessage(status: number, detail?: string): string {
    const labels: Record<number, string> = {
      401: "authentication failed",
      403: "request forbidden by TeleClaw policy",
      404: "runbook, job, or resource not found",
      409: "request conflicts with current state",
      422: "runbook inputs were rejected",
      429: "TeleClaw execution queue is full",
      500: "TeleClaw broker encountered an internal error",
      502: "Kubernetes provider is unavailable",
      504: "Kubernetes request timed out"
    };
    const label = labels[status] ?? `broker request failed (${status})`;
    return detail ? `${label}: ${detail}` : label;
  }
}
