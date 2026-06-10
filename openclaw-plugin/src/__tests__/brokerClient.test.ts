import { describe, expect, it, vi } from "vitest";
import { BrokerClient } from "../client/brokerClient.js";

describe("BrokerClient", () => {
  it("normalizes URLs and injects authorization", async () => {
    const fetchImpl = vi.fn(async (_url: string, _init?: RequestInit) => ({
      ok: true, status: 200, json: async () => ({ runbooks: [] })
    } as Response));
    const client = new BrokerClient({
      baseUrl: "https://teleclaw.example.test/",
      timeoutMs: 1000,
      token: "secret-token",
      fetchImpl: fetchImpl as unknown as typeof fetch
    });
    await client.listRunbooks();
    expect(fetchImpl.mock.calls[0]?.[0]).toBe("https://teleclaw.example.test/v1/runbooks");
    expect((fetchImpl.mock.calls[0]?.[1]?.headers as Record<string, string>).Authorization).toBe("Bearer secret-token");
  });

  it("omits authorization when no token is configured", async () => {
    const fetchImpl = vi.fn(async (_url: string, _init?: RequestInit) => ({
      ok: true, status: 200, json: async () => ({ runbooks: [] })
    } as Response));
    const client = new BrokerClient({
      baseUrl: "http://127.0.0.1:8080",
      timeoutMs: 1000,
      fetchImpl: fetchImpl as unknown as typeof fetch
    });
    await client.listRunbooks();
    expect((fetchImpl.mock.calls[0]?.[1]?.headers as Record<string, string>).Authorization).toBeUndefined();
  });

  it("maps structured API errors", async () => {
    const fetchImpl = vi.fn(async (_url: string, _init?: RequestInit) => ({
      ok: false, status: 403, json: async () => ({
        error: { code: "namespace_not_allowed", message: "namespace is not allowed", request_id: "req-1" }
      })
    } as Response));
    const client = new BrokerClient({
      baseUrl: "http://127.0.0.1:8080",
      timeoutMs: 1000,
      fetchImpl: fetchImpl as unknown as typeof fetch
    });
    await expect(client.listRunbooks()).rejects.toMatchObject({
      status: 403, code: "namespace_not_allowed", requestId: "req-1"
    });
  });

  it("reports request timeouts", async () => {
    const fetchImpl = vi.fn((_url: string, init?: RequestInit) => new Promise((_resolve, reject) => {
      init?.signal?.addEventListener("abort", () => reject(Object.assign(new Error("aborted"), { name: "AbortError" })));
    }));
    const client = new BrokerClient({
      baseUrl: "http://127.0.0.1:8080",
      timeoutMs: 5,
      fetchImpl: fetchImpl as unknown as typeof fetch
    });
    await expect(client.listRunbooks()).rejects.toThrow("timed out");
  });

  it("does not retry execution POST requests", async () => {
    const fetchImpl = vi.fn(async () => { throw new Error("network failed"); });
    const client = new BrokerClient({
      baseUrl: "http://127.0.0.1:8080",
      timeoutMs: 1000,
      fetchImpl: fetchImpl as unknown as typeof fetch
    });
    await expect(client.runRunbook({ runbook_id: "k8s.release_diagnose", input: {} })).rejects.toThrow("network failed");
    expect(fetchImpl).toHaveBeenCalledTimes(1);
  });
});
