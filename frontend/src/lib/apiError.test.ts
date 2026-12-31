import { describe, expect, it } from "vitest";
import { getErrorMessage } from "./apiError";
import { ApiError } from "./http";

describe("getErrorMessage", () => {
  it("returns null when there is no error", () => {
    expect(getErrorMessage(null)).toBeNull();
  });

  it("explains network failures", () => {
    expect(getErrorMessage(new ApiError(0, "network error"))).toBe(
      "Can't reach the server. Check your connection.",
    );
  });

  it("hides the details of internal server errors", () => {
    expect(getErrorMessage(new ApiError(500, "sql: no rows"))).toBe(
      "Internal server error. Please try again later or contact support.",
    );
  });

  it("shows the message of other API errors", () => {
    expect(getErrorMessage(new ApiError(409, "email already taken"))).toBe(
      "email already taken",
    );
  });

  it("falls back to a generic message for unknown errors", () => {
    expect(getErrorMessage(new Error("boom"))).toBe(
      "Something went wrong. Please try again.",
    );
  });
});
