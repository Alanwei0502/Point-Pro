type Category = { items: { name: string }[] };

const normalize = (text: string) => text.toLowerCase().replace(/\s+/g, "");

// 每個字都依序出現就算符合，不用連在一起：店員習慣用簡稱，例如用「宮雞」找「宮保雞丁」。
function matches(name: string, query: string): boolean {
  let from = 0;
  for (const char of query) {
    const at = name.indexOf(char, from);
    if (at < 0) {
      return false;
    }
    from = at + char.length;
  }
  return true;
}

// 只留下名稱符合的餐點，維持菜單原本的順序；沒有符合餐點的分類不出現。
export function searchMenu<C extends Category>(categories: C[], query: string): C[] {
  const wanted = normalize(query);
  if (!wanted) {
    return categories;
  }
  return categories
    .map((c) => ({ ...c, items: c.items.filter((i) => matches(normalize(i.name), wanted)) }))
    .filter((c) => c.items.length > 0);
}
