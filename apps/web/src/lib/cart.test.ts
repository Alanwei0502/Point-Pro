import { describe, expect, it } from "vitest";

import { addLine, type CartLine, isComplete, type MenuItem, newCart, parseCart, priceCart, replaceLine, toggleOption, unitPrice } from "./cart";

const option = (id: string, priceDelta = 0) => ({ id, name: id, priceDelta });
const noodle = { id: "noodle", name: "麵條", minSelect: 1, maxSelect: 1, options: [option("細"), option("粗")] };
const topping = {
  id: "topping",
  name: "加料",
  minSelect: 0,
  maxSelect: 2,
  options: [option("蛋", 20), option("叉燒", 60), option("玉米", 10)],
};
const ramen: MenuItem = { id: "ramen", name: "拉麵", description: "", price: 200, optionGroups: [noodle, topping] };

describe("選項", () => {
  it("單選直接換成新的，必選的不能取消", () => {
    expect(toggleOption(noodle, ["細", "蛋"], "粗")).toEqual(["蛋", "粗"]);
    expect(toggleOption(noodle, ["細"], "細")).toEqual(["細"]);
  });

  it("多選到上限就不能再加，可以取消", () => {
    expect(toggleOption(topping, ["蛋", "叉燒"], "玉米")).toEqual(["蛋", "叉燒"]);
    expect(toggleOption(topping, ["蛋", "叉燒"], "蛋")).toEqual(["叉燒"]);
  });

  it("必選的沒選、選項已經不存在，都不能點", () => {
    expect(isComplete(ramen, ["細", "蛋"])).toBe(true);
    expect(isComplete(ramen, ["蛋"])).toBe(false);
    expect(isComplete(ramen, ["細", "已刪除"])).toBe(false);
  });

  it("單價包含選項加價", () => {
    expect(unitPrice(ramen, ["細", "蛋", "叉燒"])).toBe(280);
  });
});

describe("購物車", () => {
  const line = { itemId: "ramen", optionIds: ["細", "蛋"], quantity: 1, note: "" };
  const items = new Map([[ramen.id, ramen]]);

  it("內容相同的合併，備註不同的分開", () => {
    const lines = addLine(addLine([line], { ...line, optionIds: ["蛋", "細"], quantity: 2 }), { ...line, note: "不要蔥" });
    expect(lines.map((l) => l.quantity)).toEqual([3, 1]);
  });

  it("修改一行時留在原本的位置，改成和另一行相同時合併", () => {
    const plain = { ...line, optionIds: ["粗"] };
    const other = { ...line, note: "不要蔥" };
    expect(replaceLine([line, plain, other], 1, { ...plain, quantity: 3 })).toEqual([line, { ...plain, quantity: 3 }, other]);
    expect(replaceLine([{ ...line, quantity: 2 }, plain, other], 2, line)).toEqual([{ ...line, quantity: 3 }, plain]);
  });

  it("用目前的菜單計算總額", () => {
    expect(priceCart([{ ...line, quantity: 2 }], items, new Set())).toMatchObject({ total: 440, orderable: true });
    const raised = new Map([[ramen.id, { ...ramen, price: 210 }]]);
    expect(priceCart([line], raised, new Set()).total).toBe(230);
  });

  describe("加入之後店家改價", () => {
    const seen = { ...line, unitPrice: 220 }; // 200 加蛋 20
    const priced = (lines: CartLine[], item: Partial<MenuItem>, soldOut: string[] = []) =>
      priceCart(lines, new Map([[ramen.id, { ...ramen, ...item }]]), new Set(soldOut));

    it("漲價、降價或選項加價改變，都標出原本的單價，總額用新的", () => {
      const pricier = { ...topping, options: [option("蛋", 30)] };
      for (const [item, total] of [
        [{ price: 230 }, 250],
        [{ price: 150 }, 170],
        [{ optionGroups: [noodle, pricier] }, 230],
      ] as const) {
        expect(priced([seen], item as Partial<MenuItem>)).toMatchObject({ total, lines: [{ previousPrice: 220 }] });
      }
    });

    it("價格沒變，或舊的購物車沒有記下單價，就不提示", () => {
      expect(priced([seen], {}).lines[0].previousPrice).toBeUndefined();
      expect(priced([line], { price: 230 }).lines[0].previousPrice).toBeUndefined();
    });

    it("不能點的只說明不能點", () => {
      expect(priced([seen], { price: 230 }, ["ramen"]).lines[0].previousPrice).toBeUndefined();
      expect(priceCart([seen], new Map(), new Set()).lines[0].previousPrice).toBeUndefined();
    });

    it("再加一份相同的，代表已經看到新的價格", () => {
      const lines = addLine([seen], { ...seen, unitPrice: 250 });
      expect(lines).toHaveLength(1);
      expect(priced(lines, { price: 230 })).toMatchObject({ total: 500, lines: [{ quantity: 2, previousPrice: undefined }] });
    });
  });

  it("售完、已刪除或空的購物車不能送出", () => {
    expect(priceCart([line], items, new Set(["ramen"])).orderable).toBe(false);
    expect(priceCart([line], new Map(), new Set()).orderable).toBe(false);
    expect(priceCart([], items, new Set()).orderable).toBe(false);
  });
});

describe("保留購物車", () => {
  const line = { itemId: "ramen", optionIds: ["細"], quantity: 2, note: "" };

  it("還原後沿用同一個 requestId，重送才不會重複點餐", () => {
    const cart = newCart([line]);
    expect(parseCart(JSON.stringify(cart))).toEqual(cart);
    expect(newCart([line]).requestId).not.toBe(cart.requestId);
  });

  it("沒有資料或資料損壞時是空的", () => {
    for (const stored of [null, "", "{", "null", "[]", '{"lines":1}', '{"lines":[]}']) {
      expect(parseCart(stored)).toEqual({ lines: [], requestId: "" });
    }
  });
});
