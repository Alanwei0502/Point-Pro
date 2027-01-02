// 斷網一年只有幾次，太久沒練習就會忘記怎麼用。
const MAX_DAYS = 30;

export const needsPractice = (practicedAt: string | undefined, now = Date.now()) =>
  !practicedAt || now - Date.parse(practicedAt) > MAX_DAYS * 24 * 60 * 60 * 1000;
