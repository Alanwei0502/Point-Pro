package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database/dbtest"
)

// PostgreSQL 的錯誤代碼：https://www.postgresql.org/docs/18/errcodes-appendix.html
const (
	codeInsufficientPrivilege = "42501" // 違反 RLS，或沒有該資料表的權限
	codeForeignKeyViolation   = "23503"
	codeCheckViolation        = "23514"
)

// brand 是一個品牌和它底下各一筆的門市、成員與門市指派。
type brand struct {
	id, locationID, memberID uuid.UUID
}

// businessTables 是有 brand_id 的資料表，以及用來比對品牌的欄位。
var businessTables = map[string]string{
	"brands":                 "id",
	"locations":              "brand_id",
	"members":                "brand_id",
	"member_locations":       "brand_id",
	"invitations":            "brand_id",
	"invitation_locations":   "brand_id",
	"audit_logs":             "brand_id",
	"menu_categories":        "brand_id",
	"menu_items":             "brand_id",
	"option_groups":          "brand_id",
	"options":                "brand_id",
	"set_groups":             "brand_id",
	"set_choices":            "brand_id",
	"location_menu_items":    "brand_id",
	"option_group_presets":   "brand_id",
	"opening_hours":          "brand_id",
	"dining_tables":          "brand_id",
	"floor_fixtures":         "brand_id",
	"reservations":           "brand_id",
	"table_holds":            "brand_id",
	"devices":                "brand_id",
	"visits":                 "brand_id",
	"visit_tokens":           "brand_id",
	"orders":                 "brand_id",
	"order_items":            "brand_id",
	"online_takeouts":        "brand_id",
	"waitlist_entries":       "brand_id",
	"offline_records":        "brand_id",
	"staff_calls":            "brand_id",
	"bills":                  "brand_id",
	"bill_shares":            "brand_id",
	"bill_share_items":       "brand_id",
	"discounts":              "brand_id",
	"custom_payment_methods": "brand_id",
	"cash_counts":            "brand_id",
	"line_pay_accounts":      "brand_id",
	"line_payments":          "brand_id",
	"subscriptions":          "brand_id",
	"printers":               "brand_id",
	"print_jobs":             "brand_id",
	"stations":               "brand_id",
	"station_printers":       "brand_id",
}

func TestBrandIsolation(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	a := seedBrand(t, db.Admin, "brand-a")
	b := seedBrand(t, db.Admin, "brand-b")

	t.Run("只讀得到自己品牌的資料", func(t *testing.T) {
		for table, column := range businessTables {
			mustInBrand(t, db.App, a.id, func(tx pgx.Tx) error {
				var own, others int
				err := tx.QueryRow(ctx,
					"SELECT count(*) FILTER (WHERE "+column+" = $1), count(*) FILTER (WHERE "+column+" <> $1) FROM "+table,
					a.id).Scan(&own, &others)
				if own != 1 || others != 0 {
					t.Errorf("%s：自己的 %d 筆（預期 1）、別人的 %d 筆（預期 0）", table, own, others)
				}
				return err
			})
		}
	})

	t.Run("沒有設定品牌時查不到任何資料", func(t *testing.T) {
		// 前面的子測試已經用同一條連線設定過品牌，這裡同時驗證設定沒有殘留。
		for table := range businessTables {
			var count int
			if err := db.App.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
				t.Fatalf("查詢 %s 失敗：%v", table, err)
			}
			if count != 0 {
				t.Errorf("%s：預期 0 筆，實際 %d 筆", table, count)
			}
		}
	})

	t.Run("改不到也刪不到別的品牌", func(t *testing.T) {
		mustInBrand(t, db.App, a.id, func(tx pgx.Tx) error {
			for sql, id := range map[string]uuid.UUID{
				"UPDATE brands SET name = 'x' WHERE id = $1":          b.id,
				"UPDATE locations SET name = 'x' WHERE id = $1":       b.locationID,
				"UPDATE members SET display_name = 'x' WHERE id = $1": b.memberID,
				"DELETE FROM members WHERE id = $1":                   b.memberID,
				"DELETE FROM member_locations WHERE member_id = $1":   b.memberID,
			} {
				tag, err := tx.Exec(ctx, sql, id)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 0 {
					t.Errorf("%q 影響了 %d 筆別的品牌的資料", sql, tag.RowsAffected())
				}
			}
			return nil
		})
	})

	t.Run("不能把資料寫進別的品牌", func(t *testing.T) {
		for name, write := range map[string]func(pgx.Tx) error{
			"新增門市": func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO locations (brand_id, slug, name) VALUES ($1, 'sneaky', 'x')", b.id)
				return err
			},
			"把自己的門市搬過去": func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE locations SET brand_id = $1 WHERE id = $2", b.id, a.locationID)
				return err
			},
		} {
			t.Run(name, func(t *testing.T) {
				wantCode(t, database.InBrand(ctx, db.App, a.id, write), codeInsufficientPrivilege)
			})
		}
	})

	t.Run("不能把成員指派到別的品牌的門市", func(t *testing.T) {
		// brand_id 是自己的，所以 RLS 會放行；擋下來的是複合外鍵。
		err := database.InBrand(ctx, db.App, a.id, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx,
				"INSERT INTO member_locations (brand_id, member_id, location_id) VALUES ($1, $2, $3)",
				a.id, a.memberID, b.locationID)
			return err
		})
		wantCode(t, err, codeForeignKeyViolation)
	})

	t.Run("稽核紀錄不能修改也不能刪除", func(t *testing.T) {
		for _, sql := range []string{"UPDATE audit_logs SET action = 'y'", "DELETE FROM audit_logs"} {
			err := database.InBrand(ctx, db.App, a.id, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, sql)
				return err
			})
			wantCode(t, err, codeInsufficientPrivilege)
		}
	})

	t.Run("可以用新的 ID 建立品牌", func(t *testing.T) {
		// 註冊開店的流程（S1-3）：先產生 ID 並設成目前的品牌，才能新增這個品牌。
		id := uuid.New()
		mustInBrand(t, db.App, id, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO brands (id, slug, name) VALUES ($1, 'brand-new', 'New')", id)
			return err
		})
	})

	t.Run("fn 失敗時整個交易 rollback", func(t *testing.T) {
		errStop := errors.New("stop")
		err := database.InBrand(ctx, db.App, a.id, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE brands SET name = 'changed' WHERE id = $1", a.id); err != nil {
				return err
			}
			return errStop
		})
		if !errors.Is(err, errStop) {
			t.Fatalf("預期回傳 fn 的錯誤，實際 %v", err)
		}
		var name string
		if err := db.Admin.QueryRow(ctx, "SELECT name FROM brands WHERE id = $1", a.id).Scan(&name); err != nil {
			t.Fatal(err)
		}
		if name == "changed" {
			t.Error("fn 失敗後資料仍然被修改")
		}
	})
}

func TestInBrandRequiresBrand(t *testing.T) {
	// 沒有品牌時在碰資料庫之前就失敗，所以不需要真的連線。
	err := database.InBrand(t.Context(), nil, uuid.Nil, func(pgx.Tx) error {
		t.Error("沒有品牌時不應該執行 fn")
		return nil
	})
	if err == nil {
		t.Fatal("沒有品牌時應該要失敗")
	}
}

func TestSchema(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	a := seedBrand(t, db.Admin, "brand-a")

	// 之後新增資料表忘記開 RLS 時，這個測試會失敗。
	t.Run("每張資料表都有 RLS 規則", func(t *testing.T) {
		rows, err := db.Admin.Query(ctx, `
			SELECT c.relname, c.relrowsecurity,
			       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid),
			       EXISTS (SELECT 1 FROM pg_attribute a
			               WHERE a.attrelid = c.oid AND a.attname = 'brand_id' AND a.attnotnull)
			FROM pg_class c
			WHERE c.relnamespace = 'public'::regnamespace
			  AND c.relkind IN ('r', 'p')
			  AND c.relname NOT IN (
			      'goose_db_version', -- goose 自己的版本表，API 沒有權限讀
			      'login_removals'    -- 登入帳號不屬於任何品牌，下面另外檢查
			  )`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()

		seen := 0
		for rows.Next() {
			var table string
			var enabled, hasPolicy, hasBrandID bool
			if err := rows.Scan(&table, &enabled, &hasPolicy, &hasBrandID); err != nil {
				t.Fatal(err)
			}
			seen++
			if !enabled || !hasPolicy {
				t.Errorf("%s 沒有 RLS：ENABLE=%v、有 policy=%v", table, enabled, hasPolicy)
			}
			if table != "brands" && !hasBrandID {
				t.Errorf("%s 沒有 NOT NULL 的 brand_id", table)
			}
			if _, ok := businessTables[table]; !ok {
				t.Errorf("%s 沒有列在 businessTables，TestBrandIsolation 不會檢查到它", table)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if seen != len(businessTables) {
			t.Errorf("預期檢查 %d 張資料表，實際 %d 張", len(businessTables), seen)
		}
	})

	t.Run("API 不能直接讀寫要刪除的登入帳號", func(t *testing.T) {
		var allowed bool
		if err := db.App.QueryRow(ctx, "SELECT has_table_privilege('login_removals', 'SELECT, INSERT, UPDATE, DELETE')").Scan(&allowed); err != nil {
			t.Fatal(err)
		}
		if allowed {
			t.Error("login_removals 包含所有品牌的人，只能經過函式存取")
		}
	})

	t.Run("API 的角色不能略過 RLS", func(t *testing.T) {
		var super, bypass, owner bool
		err := db.App.QueryRow(ctx, `
			SELECT rolsuper, rolbypassrls,
			       EXISTS (SELECT 1 FROM pg_class WHERE relowner = r.oid)
			FROM pg_roles r WHERE rolname = current_user`).Scan(&super, &bypass, &owner)
		if err != nil {
			t.Fatal(err)
		}
		if super || bypass || owner {
			t.Errorf("superuser=%v、bypassrls=%v、擁有資料表=%v，三個都應該是 false", super, bypass, owner)
		}
	})

	t.Run("網址代稱的格式", func(t *testing.T) {
		for slug, valid := range map[string]bool{
			"abc":                             true,
			"sushi-go-2":                      true,
			"123456789012345678901234567890":  true,
			"ab":                              false, // 太短
			"1234567890123456789012345678901": false, // 31 個字
			"Sushi":                           false,
			"-sushi":                          false,
			"sushi-":                          false,
			"su--shi":                         false,
			"su.shi":                          false,
			"壽司店":                             false,
			"sushi\n":                         false,
		} {
			_, err := db.Admin.Exec(ctx, "INSERT INTO brands (slug, name) VALUES ($1, 'x')", slug)
			if valid && err != nil {
				t.Errorf("%q 應該可以使用：%v", slug, err)
			}
			if !valid {
				wantCode(t, err, codeCheckViolation)
			}
		}
	})

	t.Run("只有店員沒有 Cognito 帳號", func(t *testing.T) {
		insert := func(role string, sub *string) error {
			_, err := db.Admin.Exec(ctx,
				"INSERT INTO members (brand_id, role, cognito_sub, display_name, employee_number, pin_hash) VALUES ($1, $2, $3, 'x', '1', 'x')", a.id, role, sub)
			return err
		}
		sub := "someone"
		if err := insert("staff", nil); err != nil {
			t.Errorf("應該可以新增沒有 Cognito 帳號的店員：%v", err)
		}
		wantCode(t, insert("staff", &sub), codeCheckViolation)
		wantCode(t, insert("manager", nil), codeCheckViolation)
		_, err := db.Admin.Exec(ctx, "INSERT INTO members (brand_id, role, display_name) VALUES ($1, 'staff', 'x')", a.id)
		wantCode(t, err, codeCheckViolation) // 店員一定要有 PIN
	})

	// 會清空資料表，要放在最後。
	t.Run("migration 可以回復再重新套用", func(t *testing.T) {
		if _, err := db.Migrations.DownTo(ctx, 0); err != nil {
			t.Fatalf("回復失敗：%v", err)
		}
		if _, err := db.Migrations.Up(ctx); err != nil {
			t.Fatalf("重新套用失敗：%v", err)
		}
	})
}

func seedBrand(t *testing.T, admin *pgxpool.Pool, slug string) brand {
	t.Helper()
	b := brand{id: uuid.New(), locationID: uuid.New(), memberID: uuid.New()}
	batch := &pgx.Batch{}
	batch.Queue("INSERT INTO brands (id, slug, name) VALUES ($1, $2, $2)", b.id, slug)
	batch.Queue("INSERT INTO locations (id, brand_id, slug, name) VALUES ($1, $2, 'main', 'Main')", b.locationID, b.id)
	// 兩個品牌用同一個 cognito_sub：同一個人可以是多個品牌的成員。
	batch.Queue("INSERT INTO members (id, brand_id, cognito_sub, role, display_name) VALUES ($1, $2, 'same-person', 'admin', 'Admin')", b.memberID, b.id)
	batch.Queue("INSERT INTO member_locations (brand_id, member_id, location_id) VALUES ($1, $2, $3)", b.id, b.memberID, b.locationID)
	batch.Queue("INSERT INTO audit_logs (brand_id, actor_member_id, actor_name, action) VALUES ($1, $2, 'Admin', 'x')", b.id, b.memberID)
	invitationID := uuid.New()
	batch.Queue("INSERT INTO invitations (id, brand_id, token_hash, role, display_name, expires_at) VALUES ($1, $2, $3, 'manager', 'x', now())", invitationID, b.id, []byte(slug))
	batch.Queue("INSERT INTO invitation_locations (brand_id, invitation_id, location_id) VALUES ($1, $2, $3)", b.id, invitationID, b.locationID)
	printerID := uuid.New()
	batch.Queue("INSERT INTO printers (id, brand_id, location_id, name, token_hash) VALUES ($1, $2, $3, 'x', $4)", printerID, b.id, b.locationID, []byte(slug))
	batch.Queue("INSERT INTO print_jobs (brand_id, printer_id, content) VALUES ($1, $2, '{}')", b.id, printerID)
	batch.Queue("INSERT INTO stations (brand_id, name) VALUES ($1, 'x')", b.id)
	batch.Queue("INSERT INTO station_printers (brand_id, location_id, printer_id) VALUES ($1, $2, $3)", b.id, b.locationID, printerID)
	categoryID, itemID, groupID := uuid.New(), uuid.New(), uuid.New()
	batch.Queue("INSERT INTO menu_categories (id, brand_id, name) VALUES ($1, $2, 'x')", categoryID, b.id)
	batch.Queue("INSERT INTO menu_items (id, brand_id, category_id, name, price) VALUES ($1, $2, $3, 'x', 1)", itemID, b.id, categoryID)
	batch.Queue("INSERT INTO option_groups (id, brand_id, menu_item_id, name, min_select, max_select, position) VALUES ($1, $2, $3, 'x', 0, 1, 0)", groupID, b.id, itemID)
	batch.Queue("INSERT INTO options (id, brand_id, option_group_id, name, price_delta, position) VALUES (uuidv7(), $1, $2, 'x', 0, 0)", b.id, groupID)
	setGroupID := uuid.New()
	batch.Queue("INSERT INTO set_groups (id, brand_id, menu_item_id, name, pick_count, position) VALUES ($1, $2, $3, 'x', 1, 0)", setGroupID, b.id, itemID)
	batch.Queue("INSERT INTO set_choices (id, brand_id, set_group_id, menu_item_id, price_delta, position) VALUES (uuidv7(), $1, $2, $3, 0, 0)", b.id, setGroupID, itemID)
	batch.Queue("INSERT INTO location_menu_items (brand_id, location_id, menu_item_id, availability) VALUES ($1, $2, $3, 'sold_out')", b.id, b.locationID, itemID)
	batch.Queue("INSERT INTO option_group_presets (brand_id, name, min_select, max_select, options) VALUES ($1, 'x', 0, 1, '[{}]')", b.id)
	tableID, reservationID := uuid.New(), uuid.New()
	batch.Queue("INSERT INTO opening_hours (brand_id, location_id, weekday, opens_at, closes_at) VALUES ($1, $2, 1, '10:00', '20:00')", b.id, b.locationID)
	batch.Queue("INSERT INTO dining_tables (id, brand_id, location_id, name, capacity, plan_x, plan_y, plan_width, plan_height) VALUES ($1, $2, $3, 'A1', 4, 0, 0, 2, 2)", tableID, b.id, b.locationID)
	batch.Queue("INSERT INTO floor_fixtures (brand_id, location_id, label, x, y, width, height) VALUES ($1, $2, '門口', 0, 0, 2, 1)", b.id, b.locationID)
	batch.Queue(`INSERT INTO reservations (id, brand_id, location_id, token_hash, starts_at, ends_at, party_size, guest_name, guest_phone)
		VALUES ($1, $2, $3, $4, now(), now() + interval '1 hour', 2, 'x', 'x')`, reservationID, b.id, b.locationID, []byte(slug))
	batch.Queue(`INSERT INTO table_holds (brand_id, location_id, table_id, reservation_id, period)
		VALUES ($1, $2, $3, $4, tstzrange(now(), now() + interval '1 hour'))`, b.id, b.locationID, tableID, reservationID)
	batch.Queue("INSERT INTO subscriptions (brand_id, customer_id) VALUES ($1, $2)", b.id, slug)
	batch.Queue("INSERT INTO devices (brand_id, location_id, name, token_hash) VALUES ($1, $2, 'iPad', $3)", b.id, b.locationID, []byte(slug))
	visitID, orderID := uuid.New(), uuid.New()
	batch.Queue("INSERT INTO visits (id, brand_id, location_id, party_size) VALUES ($1, $2, $3, 2)", visitID, b.id, b.locationID)
	batch.Queue("INSERT INTO visit_tokens (token_hash, brand_id, visit_id) VALUES ($1, $2, $3)", []byte(slug), b.id, visitID)
	batch.Queue("INSERT INTO orders (id, brand_id, location_id, number, visit_id, request_id) VALUES ($1, $2, $3, 1, $4, $1)", orderID, b.id, b.locationID, visitID)
	orderItemID, shareID := uuid.New(), uuid.New()
	batch.Queue("INSERT INTO order_items (id, brand_id, order_id, menu_item_id, name, options, unit_price, quantity) VALUES ($1, $2, $3, $3, 'x', '[]', 1, 1)", orderItemID, b.id, orderID)
	batch.Queue("INSERT INTO bill_shares (id, brand_id, visit_id, number, parts, discount, service_charge, total) VALUES ($1, $2, $3, 1, 2, 0, 0, 1)", shareID, b.id, visitID)
	batch.Queue("INSERT INTO bill_share_items (brand_id, share_id, order_item_id, quantity) VALUES ($1, $2, $3, 1)", b.id, shareID, orderItemID)
	batch.Queue("INSERT INTO bills (brand_id, location_id, visit_id, total, method, cashier) VALUES ($1, $2, $3, 1, 'cash', 'x')", b.id, b.locationID, visitID)
	batch.Queue("INSERT INTO staff_calls (brand_id, visit_id, kind) VALUES ($1, $2, 'help')", b.id, visitID)
	batch.Queue("INSERT INTO discounts (brand_id, location_id, name, percent) VALUES ($1, $2, 'x', 10)", b.id, b.locationID)
	batch.Queue("INSERT INTO custom_payment_methods (brand_id, location_id, name) VALUES ($1, $2, 'x')", b.id, b.locationID)
	batch.Queue("INSERT INTO cash_counts (brand_id, location_id, since, opening, received, counted, closing, counted_by) VALUES ($1, $2, now(), 0, 1, 1, 0, 'x')", b.id, b.locationID)
	batch.Queue("INSERT INTO line_pay_accounts (id, brand_id, location_id, channel_id, channel_secret) VALUES ($1, $2, $3, '1', 'x')", orderID, b.id, b.locationID)
	batch.Queue("INSERT INTO line_payments (id, brand_id, location_id, account_id, visit_id, token_hash, transaction_id, total) VALUES ($1, $2, $3, $1, $4, $5, 1, 1)", orderID, b.id, b.locationID, visitID, []byte(slug))
	batch.Queue("INSERT INTO waitlist_entries (brand_id, location_id, token_hash, number, party_size, guest_name) VALUES ($1, $2, $3, 1, 2, 'x')", b.id, b.locationID, []byte(slug))
	batch.Queue("INSERT INTO offline_records (id, brand_id, location_id, kind, visit_id, operator, happened_at) VALUES ($1, $2, $3, 'seat', $1, 'x', now())", visitID, b.id, b.locationID)
	batch.Queue("INSERT INTO online_takeouts (id, brand_id, location_id, token_hash, name, phone, pickup_at, start_at, hold_until, request, quote, total) VALUES ($1, $2, $3, $4, 'x', '1', now(), now(), now(), '[]', '[]', 1)", orderID, b.id, b.locationID, []byte(slug))
	if err := admin.SendBatch(t.Context(), batch).Close(); err != nil {
		t.Fatalf("準備品牌 %s 的資料失敗：%v", slug, err)
	}
	return b
}

func mustInBrand(t *testing.T, db database.Beginner, brandID uuid.UUID, fn func(pgx.Tx) error) {
	t.Helper()
	if err := database.InBrand(context.Background(), db, brandID, fn); err != nil {
		t.Fatalf("InBrand 失敗：%v", err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Errorf("預期 PostgreSQL 錯誤 %s，實際 %v", code, err)
	}
}
