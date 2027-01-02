package member_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/account"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/247

// logins 代替 Cognito，記下刪除了誰。
type logins struct {
	removed  []string
	platform string // 平台管理者，要保留
	err      error
}

func (l *logins) Remove(_ context.Context, subject string) (bool, error) {
	if l.err != nil || subject == l.platform {
		return false, l.err
	}
	l.removed = append(l.removed, subject)
	return true, nil
}

func subject(email string) string { return devidp.User{Email: email}.Subject() }

// join 讓 email 成為壽司購的店長，回傳成員 ID。
func (f fixture) join(t *testing.T, email string) uuid.UUID {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusOK, accept(email, f.invite(t, email, apigen.LoginRoleManager, "main")))
	return f.members(t)[email].Id
}

func remove(id uuid.UUID) apitest.Request {
	return apitest.Request{Method: "DELETE", Path: "/brands/sushi-go/members/" + id.String(), As: amy}
}

func newBrand(as, slug string) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/brands", As: as, Body: apigen.NewBrand{
		Slug: slug, Name: slug, DisplayName: "x", Location: apigen.Location{Slug: "main", Name: "本店"},
	}}
}

// passed 讓時間過了幾天。
func (f fixture) passed(t *testing.T, days int) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), `UPDATE login_removals SET due_at = due_at - make_interval(days => $1),
		deleted_at = deleted_at - make_interval(days => $1)`, days); err != nil {
		t.Fatal(err)
	}
}

// removes 執行一次每天的工作，確認刪除的是這些人。
func (f fixture) removes(t *testing.T, l *logins, emails ...string) {
	t.Helper()
	l.removed = nil
	n, err := account.RemoveLogins(t.Context(), f.DB.App, l)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{}
	for _, e := range emails {
		want = append(want, subject(e))
	}
	slices.Sort(want)
	slices.Sort(l.removed)
	if n != len(want) || !slices.Equal(l.removed, want) {
		t.Errorf("應該刪除 %v 的帳號，實際刪除 %d 個：%v", emails, n, l.removed)
	}
}

func TestRemoveLogin(t *testing.T) {
	t.Parallel()

	t.Run("離開唯一的品牌滿 7 天才刪除，而且只刪一次", func(t *testing.T) {
		t.Parallel()
		f, l := setup(t), &logins{}
		id := f.join(t, kim)
		f.passed(t, 30)
		f.removes(t, l) // 還在職
		apitest.Want[any](t, f.API, http.StatusNoContent, remove(id))
		f.passed(t, 6)
		f.removes(t, l)
		f.passed(t, 1)
		f.removes(t, l, kim)
		f.removes(t, l)
		f.passed(t, 2)
		f.removes(t, l)
	})

	t.Run("還有其他品牌就不刪；最後一個品牌也離開後重新算 7 天", func(t *testing.T) {
		t.Parallel()
		f, l := setup(t), &logins{}
		id := f.join(t, kim)
		apitest.Want[any](t, f.API, http.StatusCreated, newBrand(bob, "bob-shop"))
		invitation := apitest.Want[apigen.InvitationToken](t, f.API, http.StatusCreated, apitest.Request{
			Method: "POST", Path: "/brands/bob-shop/invitations", As: bob, Body: map[string]any{"role": "admin", "displayName": "Kim", "locations": []string{}},
		}).Token
		apitest.Want[any](t, f.API, http.StatusOK, accept(kim, invitation))

		apitest.Want[any](t, f.API, http.StatusNoContent, remove(id))
		f.passed(t, 7)
		f.removes(t, l)

		// kim 自己離開 bob-shop。
		i := slices.IndexFunc(f.in(t, "bob-shop", kim), func(m apigen.Member) bool { return m.IsMe })
		me := f.in(t, "bob-shop", kim)[i].Id
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: "/brands/bob-shop/members/" + me.String(), As: kim})
		f.passed(t, 6)
		f.removes(t, l)
		f.passed(t, 1)
		f.removes(t, l, kim)
	})

	t.Run("7 天內重新受邀就不刪", func(t *testing.T) {
		t.Parallel()
		f, l := setup(t), &logins{}
		apitest.Want[any](t, f.API, http.StatusNoContent, remove(f.join(t, kim)))
		f.passed(t, 6)
		f.join(t, kim)
		f.passed(t, 30)
		f.removes(t, l)
	})

	t.Run("平台管理者不刪，之後仍然可以加入品牌", func(t *testing.T) {
		t.Parallel()
		f, l := setup(t), &logins{platform: subject(kim)}
		apitest.Want[any](t, f.API, http.StatusNoContent, remove(f.join(t, kim)))
		f.passed(t, 7)
		f.removes(t, l)
		f.join(t, kim)
	})

	t.Run("移除失敗就不會排入刪除", func(t *testing.T) {
		t.Parallel()
		f, l := setup(t), &logins{}
		apitest.WantError(t, f.API, http.StatusConflict, "last_admin", remove(f.members(t)["Amy"].Id))
		f.passed(t, 30)
		f.removes(t, l)
	})

	t.Run("一個人刪除失敗不影響其他人；下一次再試，期間不能加入品牌", func(t *testing.T) {
		t.Parallel()
		f, l := setup(t), &logins{err: errors.New("Cognito 連不上")}
		apitest.Want[any](t, f.API, http.StatusNoContent, remove(f.join(t, kim)))
		apitest.Want[any](t, f.API, http.StatusNoContent, remove(f.join(t, bob)))
		f.passed(t, 7)
		if n, err := account.RemoveLogins(t.Context(), f.DB.App, l); n != 0 || !errors.Is(err, l.err) {
			t.Errorf("要回報失敗：%d 個，%v", n, err)
		}
		// 沒有收到回應時帳號可能已經刪除了。
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", newBrand(kim, "kim-shop"))
		l.err = nil
		f.removes(t, l, kim, bob)
	})
}

// access token 在帳號刪除之後最長還能用一小時。
func TestRemovedLoginCannotJoin(t *testing.T) {
	t.Parallel()
	f, l := setup(t), &logins{}
	apitest.Want[any](t, f.API, http.StatusNoContent, remove(f.join(t, kim)))
	f.passed(t, 7)
	f.removes(t, l, kim)

	invitation := f.invite(t, "Kim", apigen.LoginRoleManager, "main")
	apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", accept(kim, invitation))
	apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", newBrand(kim, "kim-shop"))
	// 重新註冊是另一個帳號，原本的邀請還可以用。
	apitest.Want[any](t, f.API, http.StatusOK, accept("kim+new@example.com", invitation))
}

func TestJoinWhileRemovingLogin(t *testing.T) {
	t.Parallel()
	f, l := setup(t), &logins{}
	apitest.Want[any](t, f.API, http.StatusNoContent, remove(f.join(t, kim)))
	f.passed(t, 7)
	invitation := f.invite(t, "Kim", apigen.LoginRoleManager, "main")

	// 刪除的工作正在檢查時接受邀請：要等它決定，不能兩邊都成功。
	tx, err := f.DB.App.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "SELECT claim_login_removals()"); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() { done <- f.Do(t, accept(kim, invitation)).Code }()
	f.WaitUntilBlocked(t, done)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != http.StatusUnauthorized {
		t.Errorf("帳號開始刪除之後不能加入：%d", code)
	}
	f.removes(t, l, kim)
}

func (f fixture) in(t *testing.T, brand, as string) []apigen.Member {
	t.Helper()
	return apitest.Want[[]apigen.Member](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/" + brand + "/members", As: as})
}
