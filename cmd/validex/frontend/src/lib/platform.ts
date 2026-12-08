export function isMacPlatform(
  platform = typeof navigator !== "undefined"
    ? `${navigator.platform} ${navigator.userAgent}`
    : "",
): boolean {
  return /mac|iphone|ipad|ipod/i.test(platform);
}

/**
 * Formats a primary-modifier shortcut natively for macOS (`⌘K`, `⇧⌘T`)
 * or Windows/Linux (`Ctrl+K`, `Ctrl+Shift+T`).
 */
export function formatShortcut(
  keys: string,
  mac = isMacPlatform(),
): string {
  const parts = keys.split("+").filter(Boolean);
  if (parts.length === 0) return "";
  if (mac) {
    const order = new Map([
      ["ctrl", 0],
      ["alt", 1],
      ["shift", 2],
      ["mod", 3],
    ]);
    const modifiers: string[] = [];
    const keysOnly: string[] = [];
    for (const part of parts) {
      const lower = part.toLowerCase();
      if (order.has(lower)) modifiers.push(lower);
      else keysOnly.push(part);
    }
    modifiers.sort((a, b) => (order.get(a) ?? 9) - (order.get(b) ?? 9));
    const mapMac = (token: string) => {
      switch (token.toLowerCase()) {
        case "ctrl":
          return "⌃";
        case "alt":
          return "⌥";
        case "shift":
          return "⇧";
        case "mod":
          return "⌘";
        case "enter":
          return "↵";
        default:
          return token;
      }
    };
    return [...modifiers.map(mapMac), ...keysOnly.map(mapMac)].join("");
  }
  const mapped = parts.map((part) => {
    switch (part.toLowerCase()) {
      case "mod":
        return "Ctrl";
      case "enter":
        return "Enter";
      default:
        return part;
    }
  });
  return mapped.join("+");
}
