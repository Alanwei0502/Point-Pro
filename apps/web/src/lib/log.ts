// 記錄伺服器端的錯誤。正式環境用和 Go API 相同的 JSON 格式，
// CloudWatch 的告警才算得到（infra/modules/app/monitoring.tf）；本機維持好讀的格式。
export function logError(msg: string, error: unknown, fields: Record<string, string> = {}) {
  if (process.env.NODE_ENV !== "production") {
    console.error(msg, error, fields);
    return;
  }
  const detail = error instanceof Error ? (error.stack ?? error.message) : String(error);
  console.error(JSON.stringify({ time: new Date().toISOString(), level: "ERROR", msg, error: detail, ...fields }));
}
