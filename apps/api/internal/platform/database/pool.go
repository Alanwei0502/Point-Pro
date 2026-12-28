package database

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxConns 是一個 API 程序最多同時用幾條連線。預設值是 CPU 數量，正式環境的主機只有 4 條，
// 一家門市有幾個人在排隊等鎖就會用完，其他品牌也跟著不能用。
// 正式環境的 db.t4g.micro 大約能接受 110 條，部署時新舊兩個程序同時存在也夠用。
const maxConns = 20

// sessionLimits 是每條連線的等待上限：所有品牌共用連線池，誰都不能一直佔著不還。
var sessionLimits = map[string]string{
	// 等別人的鎖。正常幾毫秒就輪到，等到 3 秒代表前面卡住了，請使用者重試比較好（ErrBusy）。
	"lock_timeout": "3s",
	// 單一 SQL 的執行時間，包含等鎖。
	"statement_timeout": "15s",
	// 交易開著卻沒有在執行 SQL。外部服務一律在交易外呼叫，所以正常不會超過一秒。
	"idle_in_transaction_session_timeout": "30s",
}

// PoolConfig 是 API 連線池的設定。整合測試也用同一份，行為才和正式環境相同。
func PoolConfig(url string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = maxConns
	for name, value := range sessionLimits {
		cfg.ConnConfig.RuntimeParams[name] = value
	}
	return cfg, nil
}
