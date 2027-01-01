// The stored unit is an integer. Do not multiply a floating-point input.
export function parseMbps(text: string): number | null | undefined {
  const clean = text.trim();
  if (!clean) return undefined;
  const parts = /^(\d+)(?:\.(\d{1,3}))?$/.exec(clean);
  if (!parts) return null;
  const kbps = Number(parts[1] + (parts[2] ?? "").padEnd(3, "0"));
  return kbps >= 100 && kbps <= 1000000 ? kbps : null;
}
export function formatMbps(kbps: number) {
  const fraction = String(kbps % 1000)
    .padStart(3, "0")
    .replace(/0+$/, "");
  return String(Math.floor(kbps / 1000)) + (fraction ? "." + fraction : "");
}
