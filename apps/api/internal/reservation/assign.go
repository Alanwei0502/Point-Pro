package reservation

import (
	"slices"

	"github.com/google/uuid"
)

type table struct {
	id       uuid.UUID
	name     string
	capacity int
}

// assign 從空桌中挑出坐得下 party 個人的桌子；坐不下時回傳 nil。
//
// 先求桌數最少（併桌對客人和門市都麻煩），桌數相同時選總座位最少的，把大桌留給大組。
// 不考慮桌子是否相鄰：系統不知道平面圖，成員入座時可以換桌。
func assign(free []table, party int) []table {
	bySize := slices.Clone(free)
	slices.SortStableFunc(bySize, func(a, b table) int { return b.capacity - a.capacity })

	// 最少要幾張：從最大的桌子開始加，加到坐得下為止。
	count, seats := 0, 0
	for _, t := range bySize {
		if seats >= party {
			break
		}
		seats += t.capacity
		count++
	}
	if seats < party {
		return nil
	}

	// 剛好 count 張、總座位不少於 party 的組合中，找總座位最少的。
	// best[n][s] 是「用 n 張桌子湊出 s 個座位」的一種選法。
	best := make([]map[int][]table, count+1)
	for n := range best {
		best[n] = map[int][]table{}
	}
	best[0][0] = []table{}
	// 由小桌開始，座位數相同時會留下先找到的，也就是編號在前的小桌。
	slices.Reverse(bySize)
	for _, t := range bySize {
		// 由多到少更新，同一張桌子才不會用兩次。
		for n := count - 1; n >= 0; n-- {
			for s, chosen := range best[n] {
				if _, ok := best[n+1][s+t.capacity]; !ok {
					best[n+1][s+t.capacity] = append(slices.Clone(chosen), t)
				}
			}
		}
	}
	fewest := -1
	for s := range best[count] {
		if s >= party && (fewest < 0 || s < fewest) {
			fewest = s
		}
	}
	return best[count][fewest]
}
