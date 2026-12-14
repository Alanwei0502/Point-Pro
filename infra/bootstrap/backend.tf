# bootstrap 的 state 也存在它自己建立的 bucket 裡。
# 第一次執行時 bucket 還不存在，要先用本機 state 建好 bucket 再搬進來，步驟見 README.md。
terraform {
  backend "s3" {
    bucket       = "point-pro-tfstate-662904412248"
    key          = "bootstrap/terraform.tfstate"
    region       = "ap-northeast-1"
    encrypt      = true
    use_lockfile = true # S3 原生鎖定：同時有兩個人 apply 時，後來的會等待或失敗

    # 和 provider 一樣，只允許 Point Pro 的帳號。
    allowed_account_ids = ["662904412248"]
  }
}
