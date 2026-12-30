import { expect, test } from "vitest";

import { parseOperators, rememberOperator } from "./recent-operators";

const chen = { employeeNumber: "7", name: "小陳" };
const lin = { employeeNumber: "12", name: "小林" };

test("最近操作的人排在最前面，同一個人不會出現兩次，名字改了就用新的", () => {
  const list = rememberOperator([chen, lin], { ...lin, name: "林店長" });
  expect(list).toEqual([{ employeeNumber: "12", name: "林店長" }, chen]);
});

test("只留最近的 8 位，離職的人會慢慢被擠掉", () => {
  const many = Array.from({ length: 9 }, (_, i) => ({ employeeNumber: String(i), name: `店員 ${i}` }));
  const list = many.reduce(rememberOperator, []);
  expect(list).toHaveLength(8);
  expect(list[0].employeeNumber).toBe("8");
  expect(list.map((o) => o.employeeNumber)).not.toContain("0");
});

test("存起來再讀出來是一樣的", () => {
  expect(parseOperators(JSON.stringify([chen, lin]))).toEqual([chen, lin]);
});

test.each([undefined, "", "not json", "{}", '[{"employeeNumber":7}]', "[null]"])("內容壞掉（%s）就當成沒有", (value) => {
  expect(parseOperators(value)).toEqual([]);
});
