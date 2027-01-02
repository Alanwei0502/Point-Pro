package reservation

import (
	"slices"

	"github.com/google/uuid"
)

type table struct {
	id       uuid.UUID
	name     string
	capacity int
	// 在座位圖上的位置與大小，單位是格。
	x, y, width, height int
	onlineBookable      bool
}

func onlineBookableTables(tables []table) []table {
	return slices.DeleteFunc(slices.Clone(tables), func(t table) bool { return !t.onlineBookable })
}

// totalSeats 是這些桌子一共有幾個座位。
func totalSeats(tables []table) int {
	sum := 0
	for _, t := range tables {
		sum += t.capacity
	}
	return sum
}

// gap 是兩張桌子在座位圖上相隔多遠，靠在一起是 0。量的是桌邊到桌邊，桌子大小不同也能比較。
// 用距離的平方：全部是整數，而且隔得越遠扣分越重。
func gap(a, b table) int {
	dx := max(0, b.x-(a.x+a.width), a.x-(b.x+b.width))
	dy := max(0, b.y-(a.y+a.height), a.y-(b.y+b.height))
	return dx*dx + dy*dy
}

// assign 從空桌中挑出坐得下 party 個人的桌子；坐不下時回傳 nil。
//
// 先求桌數最少（併桌對客人和門市都麻煩），要併桌時選座位圖上靠得最近的，同一組人才坐在一起；
// 一樣近時選總座位最少的，把大桌留給大組。
func assign(free []table, party int) []table {
	if totalSeats(free) < party {
		return nil
	}
	bySize := slices.Clone(free)
	slices.SortStableFunc(bySize, func(a, b table) int { return b.capacity - a.capacity })

	// 最少要幾張：從最大的桌子開始加，加到坐得下為止。
	count := 0
	for totalSeats(bySize[:count]) < party {
		count++
	}

	// 每張桌子輪流當第一張，各自找出附近的桌子，再比較哪一組最好。
	// 兩張時一定是最近的一組；三張以上不試所有組合（桌子多時太慢），偶爾不是總距離最短的，但每一張都是從附近找的。
	var best []table
	var bestDistance int
	for _, first := range free {
		if first.capacity < smallest(nil, bySize, count, party) {
			continue
		}
		group, distance := gather(first, free, bySize, count, party)
		if best == nil || distance < bestDistance || distance == bestDistance && totalSeats(group) < totalSeats(best) {
			best, bestDistance = group, distance
		}
	}
	return best
}

// gather 從 first 開始，每次加入離這一組最近的桌子，直到有 count 張；一樣近時選小桌。distance 是每次加入時相隔距離的總和。
func gather(first table, free, bySize []table, count, party int) (group []table, distance int) {
	group = []table{first}
	for len(group) < count {
		need := smallest(group, bySize, count, party)
		var next table
		nearest := -1
		for _, t := range free {
			if t.capacity < need || slices.Contains(group, t) {
				continue
			}
			d := gap(group[0], t)
			for _, g := range group[1:] {
				d = min(d, gap(g, t))
			}
			if nearest < 0 || d < nearest || d == nearest && t.capacity < next.capacity {
				next, nearest = t, d
			}
		}
		group = append(group, next)
		distance += nearest
	}
	return group, distance
}

// smallest 是 group 的下一張桌子至少要有幾個座位：再小的話，之後每次都選最大的桌子也坐不下。
func smallest(group, bySize []table, count, party int) int {
	need := party - totalSeats(group)
	later := count - len(group) - 1 // 下一張之後還要選幾張
	for _, t := range bySize {
		if later == 0 {
			break
		}
		if !slices.Contains(group, t) {
			need -= t.capacity
			later--
		}
	}
	return need
}
