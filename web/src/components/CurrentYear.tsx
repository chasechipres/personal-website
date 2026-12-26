"use client";

import { useSyncExternalStore } from "react";

const never = () => () => {};

// The site is a static export, so a year rendered at build time goes stale on January 1.
// The HTML carries the build's year and the browser swaps in the real one.
export default function CurrentYear({ built }: { built: number }) {
  return useSyncExternalStore(never, () => new Date().getFullYear(), () => built);
}
