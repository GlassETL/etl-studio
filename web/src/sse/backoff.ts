export type BackoffOptions = {
  initialMs?: number;
  maxMs?: number;
  factor?: number;
};

export function nextBackoff(attempt: number, options: BackoffOptions = {}): number {
  const initialMs = options.initialMs ?? 500;
  const maxMs = options.maxMs ?? 8000;
  const factor = options.factor ?? 2;
  const safeAttempt = Math.max(0, attempt);
  return Math.min(maxMs, initialMs * factor ** safeAttempt);
}
