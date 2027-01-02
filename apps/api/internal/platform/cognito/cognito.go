// Package cognito 管理 Cognito 的登入帳號。登入與驗證 token 是標準的 OIDC，在 package auth。
package cognito

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

// timeout 是處理一個帳號最多等多久，包含 SDK 自己的重試。
const timeout = 15 * time.Second

// PoolID 從 OIDC 的 issuer（https://cognito-idp.{region}.amazonaws.com/{pool}）取出 user pool。
// 不是 Cognito（本機的 devidp）時回傳 false。從 issuer 取得就不用另外設定，也不會和登入用的不同。
func PoolID(issuer string) (string, bool) {
	u, err := url.Parse(issuer)
	if err != nil || !strings.HasPrefix(u.Host, "cognito-idp.") {
		return "", false
	}
	id := strings.Trim(u.Path, "/")
	return id, id != ""
}

// Users 是一個 user pool 裡的帳號。
type Users struct {
	client *cognitoidentityprovider.Client
	pool   string
}

// New 建立 Users。awsCfg 提供區域與憑證，正式環境來自 EC2 的 IAM role。
func New(awsCfg aws.Config, pool string) *Users {
	return &Users{client: cognitoidentityprovider.NewFromConfig(awsCfg), pool: pool}
}

// Remove 刪除登入帳號，已經不存在也算成功。
// 在任何群組裡的都保留，並回傳 false：目前唯一的群組是平台管理者，他們不一定屬於哪個品牌。
func (u *Users) Remove(ctx context.Context, subject string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// 我們的 user pool 用 email 登入，所以 Username 可以直接填 sub。
	groups, err := u.client.AdminListGroupsForUser(ctx, &cognitoidentityprovider.AdminListGroupsForUserInput{
		UserPoolId: &u.pool, Username: &subject,
	})
	if notFound(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("查詢登入帳號的群組失敗：%w", err)
	}
	if len(groups.Groups) > 0 {
		return false, nil
	}
	_, err = u.client.AdminDeleteUser(ctx, &cognitoidentityprovider.AdminDeleteUserInput{UserPoolId: &u.pool, Username: &subject})
	if err != nil && !notFound(err) {
		return false, fmt.Errorf("刪除登入帳號失敗：%w", err)
	}
	return true, nil
}

func notFound(err error) bool {
	var missing *types.UserNotFoundException
	return errors.As(err, &missing)
}
