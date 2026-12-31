import { AxiosError, type AxiosAdapter, type AxiosResponse } from "axios";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClient } from "./http";

function respondWith(...replies: { status: number; data?: unknown }[]) {
  return vi.fn<AxiosAdapter>(async (config) => {
    const reply = replies.shift();
    if (!reply) throw new Error("unexpected request");
    const response: AxiosResponse = {
      status: reply.status,
      data: reply.data,
      statusText: "",
      headers: {},
      config,
    };
    if (reply.status >= 400) {
      throw new AxiosError("failed", undefined, config, null, response);
    }
    return response;
  });
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("ApiClient", () => {
  it("retries a server error once and returns the data", async () => {
    const adapter = respondWith(
      { status: 503 },
      { status: 200, data: { id: "1" } },
    );
    const result = new ApiClient({ adapter }).get("/orders/1");
    await vi.runAllTimersAsync();

    await expect(result).resolves.toEqual({ id: "1" });
    expect(adapter).toHaveBeenCalledTimes(2);
  });

  it("does not retry client errors and keeps the server's message", async () => {
    const adapter = respondWith({ status: 409, data: { error: "conflict" } });

    await expect(
      new ApiClient({ adapter }).post("/orders", {}),
    ).rejects.toMatchObject({ status: 409, message: "conflict" });
    expect(adapter).toHaveBeenCalledTimes(1);
  });

  it("maps a missing response to status 0", async () => {
    const adapter: AxiosAdapter = async (config) => {
      throw new AxiosError("offline", "ERR_NETWORK", config);
    };

    await expect(
      new ApiClient({ adapter }).get("/orders"),
    ).rejects.toMatchObject({ status: 0, message: "network error" });
  });
});
