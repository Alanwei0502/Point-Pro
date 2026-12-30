// 在這台裝置上輸入過正確 PIN 的人，換人時點名字就好，不用打員工編號。
// 只記在這台裝置，不從 API 列出門市的所有店員：那等於告訴任何拿到裝置的人有哪些員工編號。
export type RecentOperator = { employeeNumber: string; name: string };

const MAX = 8;

export const rememberOperator = (list: RecentOperator[], operator: RecentOperator): RecentOperator[] =>
  [operator, ...list.filter((o) => o.employeeNumber !== operator.employeeNumber)].slice(0, MAX);

export function parseOperators(value: string | undefined): RecentOperator[] {
  try {
    const list: unknown = JSON.parse(value ?? "");
    return Array.isArray(list) && list.every(isOperator) ? list : [];
  } catch {
    return [];
  }
}

const isOperator = (value: unknown): value is RecentOperator =>
  typeof value === "object" &&
  value !== null &&
  typeof (value as RecentOperator).employeeNumber === "string" &&
  typeof (value as RecentOperator).name === "string";
