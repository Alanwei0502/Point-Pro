package member_test

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

const (
	amy = "amy@example.com" // 開店的管理者
	kim = "kim@example.com" // 被邀請的店長
	bob = "bob@example.com" // 沒有關係的人
)

type fixture struct{ *apitest.API }

func setup(t *testing.T) fixture {
	t.Helper()
	api := apitest.New(t)
	apitest.Want[any](t, api, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: amy, Body: apigen.NewBrand{
		Slug: "sushi-go", Name: "壽司購", DisplayName: "Amy", Location: apigen.Location{Slug: "main", Name: "總店"},
	}})
	api.Subscribe(t, "sushi-go", amy) // 免費方案只能有一家門市
	apitest.Want[any](t, api, http.StatusCreated, apitest.Request{
		Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"},
	})
	return fixture{api}
}

func (f fixture) invite(t *testing.T, name string, role apigen.LoginRole, locations ...string) string {
	t.Helper()
	return apitest.Want[apigen.InvitationToken](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: "/brands/sushi-go/invitations", As: amy,
		Body: map[string]any{"role": role, "displayName": name, "locations": append([]string{}, locations...)},
	}).Token
}

func accept(as, token string) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/invitations/accept", As: as, Body: apigen.InvitationTokenInput{Token: token}}
}

func (f fixture) members(t *testing.T) map[string]apigen.Member {
	t.Helper()
	byName := map[string]apigen.Member{}
	for _, m := range apitest.Want[[]apigen.Member](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go/members", As: amy}) {
		byName[m.DisplayName] = m
	}
	return byName
}

func (f fixture) actions(t *testing.T) []string {
	t.Helper()
	var actions []string
	for _, l := range apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go/audit-logs", As: amy}) {
		actions = append(actions, l.Action)
	}
	return actions
}

func update(as string, id uuid.UUID, name string, role apigen.LoginRole, locations ...string) apitest.Request {
	return apitest.Request{
		Method: "PUT", Path: "/brands/sushi-go/members/" + id.String(), As: as,
		Body: map[string]any{"role": role, "displayName": name, "locations": append([]string{}, locations...)},
	}
}

func TestInvitationFlow(t *testing.T) {
	f := setup(t)
	token := f.invite(t, "Kim", apigen.LoginRoleManager, "main", "main")

	t.Run("接受前可以看到內容", func(t *testing.T) {
		p := apitest.Want[apigen.InvitationPreview](t, f.API, http.StatusOK, apitest.Request{
			Method: "POST", Path: "/invitations/preview", As: kim, Body: apigen.InvitationTokenInput{Token: token},
		})
		if p.BrandName != "壽司購" || p.Role != apigen.LoginRoleManager {
			t.Errorf("內容不正確：%+v", p)
		}
	})

	t.Run("已經是成員的人不能接受，邀請也不會被用掉", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "already_member", accept(amy, token))
	})

	t.Run("接受後成為店長，只看得到被指派的門市", func(t *testing.T) {
		if got := apitest.Want[apigen.AcceptedInvitation](t, f.API, http.StatusOK, accept(kim, token)); got.BrandSlug != "sushi-go" {
			t.Errorf("品牌不正確：%+v", got)
		}
		brand := apitest.Want[apigen.Brand](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go", As: kim})
		if brand.Role != "manager" || len(brand.Locations) != 1 || brand.Locations[0].Slug != "main" {
			t.Errorf("權限不正確：%+v", brand)
		}
	})

	t.Run("只能使用一次", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusNotFound, "invitation_invalid", accept(bob, token))
	})

	t.Run("過期、撤銷、亂打的邀請都不能用", func(t *testing.T) {
		expired := f.invite(t, "Expired", apigen.LoginRoleAdmin)
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE invitations SET expires_at = now() WHERE display_name = 'Expired'"); err != nil {
			t.Fatal(err)
		}
		revoked := f.invite(t, "Revoked", apigen.LoginRoleAdmin)
		pending := apitest.Want[[]apigen.Invitation](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go/invitations", As: amy})
		if len(pending) != 1 || pending[0].DisplayName != "Revoked" {
			t.Fatalf("只應該列出有效的邀請：%+v", pending)
		}
		revoke := apitest.Request{Method: "DELETE", Path: "/brands/sushi-go/invitations/" + pending[0].Id.String(), As: amy}
		apitest.Want[any](t, f.API, http.StatusNoContent, revoke)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", revoke)

		for _, bad := range []string{expired, revoked, "nope", ""} {
			apitest.WantError(t, f.API, http.StatusNotFound, "invitation_invalid", accept(bob, bad))
		}
	})

	t.Run("不存在的門市", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "unknown_location", apitest.Request{
			Method: "POST", Path: "/brands/sushi-go/invitations", As: amy,
			Body: map[string]any{"role": "manager", "displayName": "x", "locations": []string{"main", "nope"}},
		})
	})

	t.Run("留下稽核紀錄，失敗的操作不會", func(t *testing.T) {
		want := []string{"invitation_revoked", "member_invited", "member_invited", "member_joined", "member_invited", "plan_upgraded"}
		if got := f.actions(t); !slices.Equal(got, want) {
			t.Errorf("預期 %v\n實際 %v", want, got)
		}
	})

	t.Run("店長不能管理成員", func(t *testing.T) {
		for _, r := range []apitest.Request{
			{Method: "GET", Path: "/brands/sushi-go/members"},
			{Method: "GET", Path: "/brands/sushi-go/invitations"},
			{Method: "GET", Path: "/brands/sushi-go/audit-logs"},
			{Method: "DELETE", Path: "/brands/sushi-go/members/" + uuid.NewString()},
		} {
			r.As = kim
			apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", r)
		}
	})
}

func TestInvitationIsUsedOnceConcurrently(t *testing.T) {
	f := setup(t)
	token := f.invite(t, "Kim", apigen.LoginRoleManager, "main")

	codes := make([]int, 5)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			codes[i] = f.Do(t, accept(string(rune('a'+i))+"@example.com", token)).Code
		})
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 404, 404, 404, 404}) {
		t.Errorf("只應該有一個人成功：%v", codes)
	}
}

func TestManageMembers(t *testing.T) {
	f := setup(t)
	apitest.Want[any](t, f.API, http.StatusOK, accept(kim, f.invite(t, "Kim", apigen.LoginRoleManager, "main")))
	members := f.members(t)
	amyID, kimID := members["Amy"].Id, members["Kim"].Id

	t.Run("最後一位管理者不能被降級或移除", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "last_admin", update(amy, amyID, "Amy", apigen.LoginRoleManager, "main"))
		apitest.WantError(t, f.API, http.StatusConflict, "last_admin", apitest.Request{Method: "DELETE", Path: "/brands/sushi-go/members/" + amyID.String(), As: amy})
		if got := f.members(t)["Amy"]; got.Role != apigen.LoginRoleAdmin {
			t.Errorf("失敗後應該維持原狀：%+v", got)
		}
	})

	t.Run("修改門市與角色都會留下紀錄", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, update(amy, kimID, "Kim", apigen.LoginRoleManager, "taipei", "main"))
		if got := f.members(t)["Kim"].Locations; !slices.Equal(got, []string{"main", "taipei"}) {
			t.Errorf("門市不正確：%v", got)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, update(amy, kimID, "Kim", apigen.LoginRoleAdmin, "main"))
		if got := f.members(t)["Kim"]; got.Role != apigen.LoginRoleAdmin || len(got.Locations) != 0 {
			t.Errorf("管理者不應該有指派的門市：%+v", got)
		}
		logs := apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go/audit-logs", As: amy})
		role := logs[1]
		if role.Action != "member_role_changed" || role.Actor != "Amy" || role.Detail["member"] != "Kim" ||
			role.Detail["from"] != "manager" || role.Detail["to"] != "admin" {
			t.Errorf("紀錄內容不正確：%+v", role)
		}
	})

	t.Run("兩位管理者同時把對方降級，至少留下一位", func(t *testing.T) {
		// 直接同時送兩個請求，幾乎每次都是一個做完另一個才開始，測不到重疊的情況。
		// 所以自己扮演其中一方：握著鎖把 Amy 降級但還沒 commit，這時 Amy 送出把 Kim 降級的請求。
		tx, err := f.DB.Admin.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err := tx.Exec(t.Context(), "SELECT id FROM brands FOR UPDATE"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(t.Context(), "UPDATE members SET role = 'manager' WHERE id = $1", amyID); err != nil {
			t.Fatal(err)
		}

		done := make(chan int, 1)
		go func() { done <- f.Do(t, update(amy, kimID, "Kim", apigen.LoginRoleManager)).Code }()
		f.WaitUntilBlocked(t, done)
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		if code := <-done; code != http.StatusConflict {
			t.Errorf("Amy 已經不是管理者，再降級 Kim 就沒有管理者了：預期 409，收到 %d", code)
		}
	})

	t.Run("ID 格式不正確或不存在", func(t *testing.T) {
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE members SET role = 'admin'"); err != nil {
			t.Fatal(err)
		}
		apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", apitest.Request{Method: "DELETE", Path: "/brands/sushi-go/members/nope", As: amy})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "DELETE", Path: "/brands/sushi-go/members/" + uuid.NewString(), As: amy})
	})

	t.Run("移除後立刻失去權限", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: "/brands/sushi-go/members/" + kimID.String(), As: amy})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: "/brands/sushi-go", As: kim})
	})
}

func TestMyEmployeeNumber(t *testing.T) {
	f := setup(t)
	apitest.Want[any](t, f.API, http.StatusOK, accept(kim, f.invite(t, "Kim", "manager", "main")))
	want := func(t *testing.T, as, expected string) {
		t.Helper()
		got := ""
		if n := apitest.Want[apigen.MyPin](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go/pin", As: as}).EmployeeNumber; n != nil {
			got = *n
		}
		if got != expected {
			t.Errorf("%s 的員工編號：預期 %q，實際 %q", as, expected, got)
		}
	}

	t.Run("還沒設定時沒有員工編號", func(t *testing.T) {
		want(t, amy, "")
	})

	t.Run("設定之後每個人只看到自己的", func(t *testing.T) {
		for as, number := range map[string]string{amy: "1", kim: "2"} {
			apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
				Method: "PUT", Path: "/brands/sushi-go/pin", As: as, Body: apigen.PinCredential{EmployeeNumber: number, Pin: "274913"},
			})
		}
		want(t, amy, "1")
		want(t, kim, "2")
	})
}
