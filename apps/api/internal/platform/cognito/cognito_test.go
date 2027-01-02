package cognito_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/cognito"
)

func TestPoolID(t *testing.T) {
	for issuer, want := range map[string]string{
		"https://cognito-idp.ap-east-2.amazonaws.com/ap-east-2_AbC123": "ap-east-2_AbC123",
		"https://cognito-idp.ap-east-2.amazonaws.com/":                 "",
		"http://devidp:8090": "",
		"":                   "",
	} {
		if got, ok := cognito.PoolID(issuer); got != want || ok != (want != "") {
			t.Errorf("PoolID(%q) = %q, %v，預期 %q", issuer, got, ok, want)
		}
	}
}

func TestRemove(t *testing.T) {
	const missing = `{"__type":"UserNotFoundException","message":"User does not exist."}`
	tests := []struct {
		name string
		// 每個動作的回應，空字串代表成功。
		groups, deleted string
		want            bool
		wantErr         bool
		wantCalls       []string
	}{
		{"刪除帳號", `{"Groups":[]}`, "", true, false, []string{"AdminListGroupsForUser", "AdminDeleteUser"}},
		{"平台管理者保留", `{"Groups":[{"GroupName":"platform-admin"}]}`, "", false, false, []string{"AdminListGroupsForUser"}},
		{"已經不存在", missing, "", true, false, []string{"AdminListGroupsForUser"}},
		{"檢查之後才被刪除", `{"Groups":[]}`, missing, true, false, []string{"AdminListGroupsForUser", "AdminDeleteUser"}},
		{"沒有權限", `{"Groups":[]}`, `{"__type":"NotAuthorizedException","message":"no"}`, false, true, []string{"AdminListGroupsForUser", "AdminDeleteUser"}},
		{"查不到群組時不能刪除", `{"__type":"NotAuthorizedException","message":"no"}`, "", false, true, []string{"AdminListGroupsForUser"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, action, _ := strings.Cut(r.Header.Get("X-Amz-Target"), ".")
				calls = append(calls, action)
				var in struct{ UserPoolId, Username string }
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.UserPoolId != "pool" || in.Username != "sub-1" {
					t.Errorf("請求不正確：%+v %v", in, err)
				}
				body := map[string]string{"AdminListGroupsForUser": tt.groups, "AdminDeleteUser": tt.deleted}[action]
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				if strings.Contains(body, "__type") {
					w.WriteHeader(http.StatusBadRequest)
				}
				_, _ = fmt.Fprint(w, body)
			}))
			defer srv.Close()
			users := cognito.New(aws.Config{
				Region: "ap-east-2", BaseEndpoint: &srv.URL, Credentials: credentials.NewStaticCredentialsProvider("id", "secret", ""),
			}, "pool")

			got, err := users.Remove(t.Context(), "sub-1")
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("Remove = %v, %v", got, err)
			}
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("呼叫了 %v，預期 %v", calls, tt.wantCalls)
			}
		})
	}
}
