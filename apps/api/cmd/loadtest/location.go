package main

import (
	"context"
	"fmt"
	"path"
	"sync"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
)

// location 是一家正在營業的門市。
type location struct {
	c       *client
	slug    string // 品牌的代稱；每個品牌一家門市
	path    string // API 路徑的開頭
	devices []string
	as      credential // 門市裝置上的店員
	menu    []apigen.OrderLineInput
	prices  map[uuid.UUID]int
	tables  []uuid.UUID

	mu     sync.Mutex
	visits []visit // 和 tables 的順序相同
}

type visit struct {
	id   uuid.UUID
	link string
}

const (
	brandName     = "壓力測試"
	itemsPerOrder = 3
)

// openLocation 註冊品牌，設定菜單、桌位與裝置，並讓每一桌都入座、點好第一輪。
func openLocation(ctx context.Context, c *client, owner string) (*location, error) {
	slug := "load-" + uuid.NewString()[24:]
	l := &location{c: c, slug: slug, path: "/brands/" + slug + "/locations/main", prices: map[uuid.UUID]int{}}
	as := credential{"Authorization", "Bearer " + owner}

	if err := c.call(ctx, as, "POST", "/brands", apigen.NewBrand{
		Slug: slug, Name: brandName, DisplayName: "店長", Location: apigen.Location{Slug: "main", Name: "本店"},
	}, nil); err != nil {
		return nil, err
	}
	if err := l.createMenu(ctx, as); err != nil {
		return nil, err
	}
	plan := apigen.FloorPlanInput{RemovedTables: []uuid.UUID{}, Plan: apigen.FloorPlan{Columns: 24, Rows: 14, Fixtures: []apigen.FloorFixture{}}}
	for n := range tables {
		id := uuid.New()
		l.tables = append(l.tables, id)
		plan.Tables = append(plan.Tables, apigen.Table{Id: id, Name: fmt.Sprintf("A%d", n+1), Capacity: 4, OnlineBookable: true, Placement: apigen.TablePlacement{
			X: n % 8 * 3, Y: n / 8 * 3, Width: 2, Height: 2, Shape: apigen.ShapeRectangle,
		}})
	}
	if err := c.call(ctx, as, "PUT", l.path+"/floor-plan", plan, nil); err != nil {
		return nil, err
	}
	if err := l.bindDevices(ctx, as); err != nil {
		return nil, err
	}
	l.visits = make([]visit, tables)
	for t := range tables {
		if err := l.seat(ctx, t); err != nil {
			return nil, err
		}
		if err := l.order(ctx, t); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// createMenu 建立 4 個分類、共 40 道餐點，其中一半有選項。
func (l *location) createMenu(ctx context.Context, as credential) error {
	for n := range 4 {
		var category apigen.Created
		if err := l.c.call(ctx, as, "POST", "/brands/"+l.slug+"/menu/categories",
			apigen.CreateMenuCategoryJSONRequestBody{Name: fmt.Sprintf("分類 %d", n+1)}, &category); err != nil {
			return err
		}
		for i := range 10 {
			in := apigen.MenuItemInput{
				CategoryId: category.Id, Name: fmt.Sprintf("餐點 %d-%d", n+1, i+1), Description: "每日現做，數量有限，售完為止。",
				Price: 100 + 10*i, OptionGroups: []apigen.MenuOptionGroupInput{},
			}
			if i%2 == 1 {
				in.OptionGroups = append(in.OptionGroups, apigen.MenuOptionGroupInput{Name: "加料", MinSelect: 0, MaxSelect: 2, Options: []apigen.MenuOptionInput{
					{Name: "加麵", PriceDelta: 20}, {Name: "加蛋", PriceDelta: 15}, {Name: "加青菜", PriceDelta: 25},
				}})
			}
			var item apigen.Created
			if err := l.c.call(ctx, as, "POST", "/brands/"+l.slug+"/menu/items", in, &item); err != nil {
				return err
			}
			l.menu = append(l.menu, apigen.OrderLineInput{ItemId: item.Id, Quantity: 1, OptionIds: []uuid.UUID{}})
			l.prices[item.Id] = in.Price
		}
	}
	return nil
}

func (l *location) bindDevices(ctx context.Context, as credential) error {
	pin := apigen.PinCredential{EmployeeNumber: "101", Pin: "640719"}
	if err := l.c.call(ctx, as, "POST", l.path+"/staff",
		apigen.NewStaff{DisplayName: "店員", EmployeeNumber: pin.EmployeeNumber, Pin: pin.Pin}, nil); err != nil {
		return err
	}
	for _, screen := range screens {
		var device, operator apigen.DeviceCredential
		if err := l.c.call(ctx, as, "POST", l.path+"/devices", apigen.DeviceInput{Name: path.Base(screen.path)}, &device); err != nil {
			return err
		}
		if err := l.c.call(ctx, credential{"Device-Token", device.Token}, "POST", "/device/operator", pin, &operator); err != nil {
			return err
		}
		// 和網頁的 cookie 相同（src/lib/auth/cookies.ts）。
		l.devices = append(l.devices, "pp_device="+device.Token+"; pp_operator="+operator.Token)
		l.as = credential{"Operator-Token", operator.Token}
	}
	return nil
}

func (l *location) link(table int) string { return l.visit(table).link }

func (l *location) visit(table int) visit {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.visits[table]
}

func (l *location) seat(ctx context.Context, table int) error {
	var created apigen.Created
	if err := l.c.call(ctx, l.as, "POST", l.path+"/visits",
		apigen.SeatInput{PartySize: 4, TableIds: []uuid.UUID{l.tables[table]}}, &created); err != nil {
		return err
	}
	var link apigen.OrderLink
	if err := l.c.call(ctx, l.as, "POST", l.path+"/visits/"+created.Id.String()+"/order-link", nil, &link); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.visits[table] = visit{id: created.Id, link: link.Url}
	return nil
}

// order 是顧客用手機點三道餐點。
func (l *location) order(ctx context.Context, table int) error {
	in := apigen.GuestOrderInput{RequestId: uuid.New(), Token: path.Base(l.link(table))}
	for _, i := range pick(len(l.menu), itemsPerOrder) {
		in.Items = append(in.Items, l.menu[i])
		in.ExpectedTotal += l.prices[l.menu[i].ItemId]
	}
	return l.c.call(ctx, credential{}, "POST", "/visits/orders", in, nil)
}

// serveItem 把最早的一份還沒上的餐點標成已上。
func (l *location) serveItem(ctx context.Context) error {
	var pending apigen.PendingOrders
	if err := l.c.call(ctx, l.as, "GET", l.path+"/orders", nil, &pending); err != nil {
		return err
	}
	for _, o := range pending.Orders {
		for _, i := range o.Items {
			if i.ServedQuantity < i.Quantity-i.CancelledQuantity {
				return l.c.call(ctx, l.as, "PUT", l.path+"/order-items/"+i.Id.String()+"/served",
					apigen.ServedInput{ServedQuantity: i.Quantity - i.CancelledQuantity, Version: i.Version}, nil)
			}
		}
	}
	return nil
}

// turnTable 替一桌結帳、離席，再讓下一組客人入座。
func (l *location) turnTable(ctx context.Context, table int) error {
	v := l.visit(table)
	var guest apigen.GuestVisit
	if err := l.c.call(ctx, credential{}, "POST", "/visits/lookup", apigen.VisitToken{Token: path.Base(v.link)}, &guest); err != nil {
		return err
	}
	at := l.path + "/visits/" + v.id.String()
	if guest.Charges.Total > 0 {
		if err := l.c.call(ctx, l.as, "POST", at+"/checkout", apigen.CheckoutInput{ExpectedTotal: guest.Charges.Total, Method: "cash"}, nil); err != nil {
			return err
		}
	}
	if err := l.c.call(ctx, l.as, "POST", at+"/end", nil, nil); err != nil {
		return err
	}
	return l.seat(ctx, table)
}
