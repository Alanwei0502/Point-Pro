# state 放在 bootstrap 建立的 bucket，用不同的 key 和其他目錄分開。
# 各參數的說明見 ../bootstrap/backend.tf。
terraform {
  backend "s3" {
    bucket                 = "point-pro-tfstate-662904412248"
    key                    = "persistent/terraform.tfstate"
    region                 = "ap-east-2"
    encrypt                = true
    use_lockfile           = true
    skip_region_validation = true
    allowed_account_ids    = ["662904412248"]
  }
}
