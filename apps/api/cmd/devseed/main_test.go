package main

import (
	"testing"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/config"
)

func TestLoadOptions(t *testing.T) {
	const subject = "0b3f1c1e-6f0a-4a57-9d8e-2f3f5a1c7d10"
	for name, tc := range map[string]struct {
		env     config.Env
		vars    map[string]string
		wantErr string
	}{
		"prod 沒有 ALLOW_SEED，拒絕執行": {
			env: config.EnvProduction, vars: map[string]string{"SEED_ADMIN_SUBJECT": subject}, wantErr: "這個環境不能建立示範資料",
		},
		"QA 沒有指定管理者，拒絕執行": {
			env: config.EnvProduction, vars: map[string]string{"ALLOW_SEED": "true"}, wantErr: "沒有設定 SEED_ADMIN_SUBJECT",
		},
		"QA 指定管理者後可以執行": {
			env: config.EnvProduction, vars: map[string]string{"ALLOW_SEED": "true", "SEED_ADMIN_SUBJECT": subject},
		},
		"本機要有模擬的 S3": {
			env: config.EnvDevelopment, wantErr: "沒有設定 SEED_S3_ENDPOINT",
		},
		"本機可以執行": {
			env: config.EnvDevelopment, vars: map[string]string{"SEED_S3_ENDPOINT": "http://s3:9090"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			opts, err := loadOptions(tc.env, func(key string) string { return tc.vars[key] })
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("錯誤是 %v，應該是 %s", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if opts.adminSubject == "" {
				t.Error("沒有管理者")
			}
			if tc.env == config.EnvProduction && opts.adminSubject != subject {
				t.Errorf("管理者是 %s，應該是指定的 %s", opts.adminSubject, subject)
			}
		})
	}
}
