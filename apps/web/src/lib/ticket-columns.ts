export type TicketRow = { height: number; inSet: boolean };

export function columnStarts(rows: TicketRow[], { first, rest }: { first: number; rest: number }): number[] {
  if (total(rows) <= first) {
    return [];
  }
  const starts: number[] = [];
  let left = first;
  rows.forEach((row, i) => {
    const set = total(wholeSet(rows, i));
    const needed = set <= rest ? set : row.height;
    const onlyHeaderAbove = i === 0;
    if (needed > left && !(onlyHeaderAbove && needed > rest)) {
      starts.push(i);
      left = row.inSet ? rest - setName(rows, i).height : rest;
    }
    left -= row.height;
  });
  return starts;
}

const total = (rows: TicketRow[]) => rows.reduce((sum, r) => sum + r.height, 0);

function wholeSet(rows: TicketRow[], start: number) {
  if (rows[start].inSet) {
    return [rows[start]];
  }
  const next = rows.findIndex((r, i) => i > start && !r.inSet);
  return rows.slice(start, next === -1 ? undefined : next);
}

const setName = (rows: TicketRow[], at: number) => rows.slice(0, at).findLast((r) => !r.inSet) ?? rows[at];
