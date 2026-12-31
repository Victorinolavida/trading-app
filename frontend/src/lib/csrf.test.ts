import { afterEach, describe, expect, it, vi } from "vitest";
import { CSRF_COOKIE_NAME, getCsrfToken, needsCsrfHeader } from "./csrf";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("getCsrfToken", () => {
  it("reads and decodes the csrf cookie among other cookies", () => {
    vi.stubGlobal("document", {
      cookie: `theme=dark; ${CSRF_COOKIE_NAME}=abc%3D.sig; other=1`,
    });
    expect(getCsrfToken()).toBe("abc=.sig");
  });

  it("ignores cookies whose name only ends with the csrf cookie name", () => {
    vi.stubGlobal("document", { cookie: `x${CSRF_COOKIE_NAME}=nope` });
    expect(getCsrfToken()).toBeNull();
  });
});

describe("needsCsrfHeader", () => {
  it.each(["POST", "put", "PATCH", "delete"])(
    "requires it for %s",
    (method) => {
      expect(needsCsrfHeader(method)).toBe(true);
    },
  );

  it.each(["GET", "head", "OPTIONS"])(
    "does not require it for %s",
    (method) => {
      expect(needsCsrfHeader(method)).toBe(false);
    },
  );
});
