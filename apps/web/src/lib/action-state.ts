// Server Action 回給表單的結果。
export type ActionState = {
  // 錯誤代碼，對應訊息檔的 Errors.{code}。
  error?: string;
  // 是哪一個造成的，例如桌號，會放進錯誤訊息的 {subject}。
  subject?: string;
  // 每次成功都不同，讓表單知道要清空或關閉。
  succeededAt?: number;
  // 成功後要顯示的內容，例如邀請連結。
  data?: Record<string, string>;
};
