// Server Action 回給表單的結果。
export type ActionState = {
  // 錯誤代碼，對應訊息檔的 Errors.{code}。
  error?: string;
  // 每次成功都不同，讓表單知道要清空或關閉。
  succeededAt?: number;
};
