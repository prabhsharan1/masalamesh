const DEFAULT_PRIVATE_KEY_RE = /api.?key|byok|otari.?key|token|secret|password|authorization/i;

/**
 * Recursively strips credentials and private session fields before any
 * cross-origin peer agent call or backend payload dispatch (WWAW sly_data firewall).
 */
export function stripSlyData<T>(
  payload: T,
  extraPrivateKeys: string[] = []
): { sanitized: T; strippedKeys: string[] } {
  const exactSet = new Set(extraPrivateKeys.map((k) => k.toLowerCase()));
  const strippedKeys: string[] = [];

  function walk(value: unknown, path: string): unknown {
    if (Array.isArray(value)) {
      return value.map((item, idx) => walk(item, `${path}[${idx}]`));
    }
    if (value && typeof value === "object") {
      const out: Record<string, unknown> = {};
      for (const [key, val] of Object.entries(value as Record<string, unknown>)) {
        const lower = key.toLowerCase();
        if (exactSet.has(lower) || DEFAULT_PRIVATE_KEY_RE.test(key)) {
          strippedKeys.push(path ? `${path}.${key}` : key);
          continue;
        }
        out[key] = walk(val, path ? `${path}.${key}` : key);
      }
      return out;
    }
    return value;
  }

  return {
    sanitized: walk(payload, "") as T,
    strippedKeys,
  };
}
