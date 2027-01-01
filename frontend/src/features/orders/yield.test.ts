import { describe, expect, it } from "vitest";
import { percentToFraction, yieldFormatter } from "./yield";

describe("percentToFraction", () => {
  it.each([
    ["8.5", "0.085"],
    ["0.07", "0.0007"],
    ["4.8985", "0.048985"],
    ["10", "0.1"],
    ["100", "1"],
    ["1000", "10"],
  ])("converts %s%% to %s", (percent, fraction) => {
    expect(percentToFraction(percent)).toBe(fraction);
  });
});

describe("yieldFormatter", () => {
  it.each([
    [0.085, "8.50%"],
    [0.048985, "4.8985%"],
    [-0.0012, "-0.12%"],
  ])("formats %s as %s", (fraction, text) => {
    expect(yieldFormatter.format(fraction)).toBe(text);
  });
});
