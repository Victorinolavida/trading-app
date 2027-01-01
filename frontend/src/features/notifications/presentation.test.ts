import { describe, expect, it } from "vitest";
import { describeReason } from "./presentation";

describe("describeReason", () => {
  it("explains known discard reasons", () => {
    expect(describeReason("internal_crossing")).toMatch(/your own orders/);
    expect(describeReason("insufficient_liquidity")).toMatch(/not enough/);
  });

  it("shows unknown reasons in a readable form", () => {
    expect(describeReason("price_out_of_band")).toBe("price out of band");
  });

  it("returns nothing when there is no reason", () => {
    expect(describeReason(undefined)).toBeUndefined();
    expect(describeReason("")).toBeUndefined();
  });
});
