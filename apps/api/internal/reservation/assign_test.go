package reservation

import (
	"slices"
	"testing"
)

func TestAssign(t *testing.T) {
	cases := map[string]struct {
		capacities []int
		party      int
		want       []int // 選到的桌子的容納人數，由小到大；nil 代表坐不下
	}{
		"選最小的一張":          {[]int{8, 4, 2, 6}, 3, []int{4}},
		"剛好坐滿":            {[]int{4, 2}, 4, []int{4}},
		"能坐一張就不併桌":        {[]int{2, 2, 10}, 4, []int{10}},
		"要併桌時座位浪費最少":      {[]int{4, 4, 6, 6}, 9, []int{4, 6}},
		"貪心會選錯：不能只從最大的開始": {[]int{6, 5, 4, 4}, 8, []int{4, 4}},
		"需要三張":            {[]int{2, 2, 4, 4}, 9, []int{2, 4, 4}},
		"全部加起來還是坐不下":      {[]int{2, 4}, 7, nil},
		"沒有空桌":            {nil, 1, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var free []table
			for _, n := range c.capacities {
				free = append(free, table{capacity: n})
			}
			var got []int
			for _, x := range assign(free, c.party) {
				got = append(got, x.capacity)
			}
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("預期 %v，實際 %v", c.want, got)
			}
		})
	}
}

// 桌子多、人數多時也要很快：每一個時段都會呼叫一次。
func BenchmarkAssign(b *testing.B) {
	var free []table
	for i := range 100 {
		free = append(free, table{capacity: 2 + i%7})
	}
	for b.Loop() {
		assign(free, 50)
	}
}
