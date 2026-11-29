/**
 * Splits a Windows or POSIX file path into a short display name (with middle-truncation
 * so extensions and .partN.rar suffixes remain visible) and a compact parent breadcrumb.
 */
export function formatShortPath(fullPath: string, maxNameLen = 42): {
  name: string;
  parent: string;
} {
  const normalized = fullPath.replace(/\//g, "\\");
  // Handle drive roots like "C:\"
  if (/^[a-zA-Z]:\\?$/.test(normalized)) {
    return { name: normalized.endsWith("\\") ? normalized : `${normalized}\\`, parent: "Drive Root" };
  }

  const trimmed = normalized.replace(/\\+$/, "");
  const lastSep = trimmed.lastIndexOf("\\");
  if (lastSep === -1) {
    return { name: middleTruncate(trimmed, maxNameLen), parent: "" };
  }

  const rawName = trimmed.slice(lastSep + 1);
  const rawParent = trimmed.slice(0, lastSep);

  return {
    name: middleTruncate(rawName, maxNameLen),
    parent: compactParent(rawParent),
  };
}

/**
 * Truncates the middle of a long filename so both the start and the trailing
 * extension / part number (e.g. "...part1.rar") stay readable.
 */
export function middleTruncate(text: string, maxLen: number): string {
  if (text.length <= maxLen || maxLen < 12) return text;
  const keepEnd = Math.min(16, Math.floor(maxLen * 0.4));
  const keepStart = maxLen - keepEnd - 3;
  return `${text.slice(0, keepStart)}...${text.slice(text.length - keepEnd)}`;
}

/**
 * Compresses deep parent paths (e.g. "C:\Users\SAMEER\Downloads\Compressed")
 * into "C:\...\Downloads\Compressed" when longer than 40 characters.
 */
function compactParent(parent: string): string {
  if (parent.length <= 44) return parent;
  const parts = parent.split("\\").filter(Boolean);
  if (parts.length <= 3) return parent;
  return `${parts[0]}\\...\\${parts.slice(-2).join("\\")}`;
}
