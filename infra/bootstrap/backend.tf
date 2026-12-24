# bootstrap 的 state 也存在它自己建立的 bucket 裡。
# 第一次執行時 bucket 還不存在，要先把 state 存成檔案、建好 bucket 再搬進來，步驟見 README.md 的附錄。
terraform {
  backend "s3" {
    bucket       = "point-pro-tfstate-662904412248"
    key          = "bootstrap/terraform.tfstate"
    region       = "ap-east-2"
    encrypt      = true
    use_lockfile = true # S3 原生鎖定：同時有兩個人 apply 時，後來的會等待或失敗

    # 台北是新的 region，較舊的 Terraform（例如 1.13.0）內建清單裡沒有，會報 Invalid AWS Region。
    # 這只是略過名稱檢查，實際連到哪個 region 不受影響。
    skip_region_validation = true

    # 和 provider 一樣，只允許 Point Pro 的帳號。
    allowed_account_ids = ["662904412248"]
  }
}
