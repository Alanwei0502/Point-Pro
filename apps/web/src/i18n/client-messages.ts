import type { Messages } from "next-intl";

type Namespace = keyof Messages;

// 顧客頁的 Client Component 用到的翻譯。漏掉或多餘時 client-messages.test.ts 會失敗。
export const shopNamespaces: Namespace[] = [
  "Common",
  "Errors",
  "LocaleSwitcher",
  "Ordering",
  "Payment",
  "Shop",
  "ThemeToggle",
];

export function pick(messages: Messages, namespaces: Namespace[]): Partial<Messages> {
  return Object.fromEntries(namespaces.map((name) => [name, messages[name]]));
}
