// The API uses fractions for yields ("0.085"); people read and type percentages.

/** Formats a yield fraction, e.g. 0.085 as "8.50%". */
export const yieldFormatter = new Intl.NumberFormat("en-US", {
  style: "percent",
  minimumFractionDigits: 2,
  // The backend stores six decimals of the fraction.
  maximumFractionDigits: 4,
});

/** Converts a typed percentage to the fraction sent to the API: "8.5" to "0.085". */
export function percentToFraction(percent: string): string {
  // Rounding hides binary artifacts such as 0.07 / 100 = 0.0007000000000000001.
  return (Number(percent) / 100).toFixed(8).replace(/\.?0+$/, "");
}
