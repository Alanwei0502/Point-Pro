# state 放在 bootstrap 建立的 bucket，用不同的 key 和其他目錄分開。
# 各參數的說明見 ../bootstrap/backend.tf。
#
# key 仍然叫 persistent：這個目錄以前的名字。ECR 可能已經用它建立過，改了 key 會想重建一次。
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
