package reservation

import (
	"slices"
	"testing"

	"github.com/google/uuid"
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
				free = append(free, table{id: uuid.New(), capacity: n})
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

// 併桌要選座位圖上靠在一起的桌子，桌號相近的不一定在旁邊。
func TestAssignNearestTables(t *testing.T) {
	// at 是一張 2×2 的桌子，x、y 是左上角的格子。
	at := func(name string, capacity, x, y int) table {
		return table{id: uuid.New(), name: name, capacity: capacity, x: x, y: y, width: 2, height: 2}
	}
	big := table{id: uuid.New(), name: "B1", capacity: 4, x: 3, y: 0, width: 6, height: 6}
	cases := map[string]struct {
		free  []table
		party int
		want  []string
	}{
		"桌號連續但換了一排，選同一排的": {
			[]table{at("A2", 4, 3, 0), at("A3", 4, 6, 0), at("A4", 4, 0, 5)}, 8, []string{"A2", "A3"},
		},
		"同一排的桌號比較後面也一樣": {
			[]table{at("A3", 4, 6, 0), at("A4", 4, 0, 5), at("A5", 4, 3, 5)}, 8, []string{"A4", "A5"},
		},
		"桌號不連續但就在旁邊": {
			[]table{at("A1", 4, 0, 0), at("A2", 4, 12, 0), at("A3", 4, 20, 0), at("C9", 4, 0, 3)}, 8, []string{"A1", "C9"},
		},
		"三張都要靠在一起": {
			[]table{at("A1", 2, 0, 0), at("A2", 2, 20, 0), at("A3", 2, 3, 0), at("A4", 2, 20, 9), at("A5", 2, 6, 0)}, 6, []string{"A1", "A3", "A5"},
		},
		"寧可多幾個空位也不要分開坐": {
			[]table{at("A1", 4, 0, 0), at("A2", 4, 20, 0), at("A3", 6, 3, 0)}, 8, []string{"A1", "A3"},
		},
		"一樣近時空位最少": {
			[]table{at("A1", 4, 3, 0), at("A2", 6, 0, 0), at("A3", 4, 6, 0)}, 8, []string{"A1", "A3"},
		},
		"量桌邊的距離，大桌不會因為中心比較遠而吃虧": {
			[]table{at("A1", 4, 0, 0), big, at("A2", 4, 0, 5)}, 8, []string{"A1", "B1"},
		},
		"最近的桌子坐不下，選坐得下的": {
			[]table{at("A1", 6, 0, 0), at("A2", 2, 3, 0), at("A3", 6, 9, 0)}, 12, []string{"A1", "A3"},
		},
		"能坐一張就不併桌，再近也一樣": {
			[]table{at("A1", 2, 0, 0), at("A2", 2, 3, 0), at("A3", 8, 20, 9)}, 4, []string{"A3"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, x := range assign(c.free, c.party) {
				got = append(got, x.name)
			}
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("預期 %v，實際 %v", c.want, got)
			}
		})
	}
}

// 桌子多、人數多時也要很快：分配時鎖著整家門市。
func BenchmarkAssign(b *testing.B) {
	var free []table
	for i := range 100 {
		free = append(free, table{id: uuid.New(), capacity: 2 + i%7, x: i % 10 * 3, y: i / 10 * 3, width: 2, height: 2})
	}
	for b.Loop() {
		assign(free, 50)
	}
}
