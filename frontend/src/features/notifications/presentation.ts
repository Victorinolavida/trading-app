export const notificationTitles: Record<string, string> = {
  "order.created": "Order created",
  "order.canceled": "Order canceled",
  "order.expired": "Order expired",
  "order.executed": "Order executed",
  "order.discarded": "Order discarded",
};

const discardReasons: Record<string, string> = {
  internal_crossing:
    "Internal crossing: it would have matched one of your own orders.",
  insufficient_liquidity:
    "Insufficient liquidity: not enough orders to fill the full quantity.",
};

// An unknown code is still shown, so a new backend reason is never hidden.
export function describeReason(reason: unknown): string | undefined {
  if (typeof reason !== "string" || !reason) return undefined;
  return discardReasons[reason] ?? reason.replaceAll("_", " ");
}
