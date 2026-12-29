# 網路：
#
#   網際網路 ── internet gateway ── 公有子網路（EC2）
#                                       │ 只有 EC2 能連 5432
#                                  私有子網路 × 2（RDS，沒有通往網際網路的路）
#
# 沒有 NAT Gateway：一個月要 US$30 以上，比 EC2 還貴。需要連外的只有 EC2，
# 直接放在公有子網路，再用安全群組擋掉所有連入的連線。

# 可用區（AZ）：同一個 region 裡彼此獨立的機房。過濾掉需要另外啟用的 Local Zone。
data "aws_availability_zones" "available" {
  state = "available"

  filter {
    name   = "opt-in-status"
    values = ["opt-in-not-required"]
  }
}

locals {
  # RDS 規定子網路至少要跨兩個 AZ，就算只跑單一 AZ 的資料庫也一樣。
  azs = slice(data.aws_availability_zones.available.names, 0, 2)
}

resource "aws_vpc" "main" {
  cidr_block           = var.vpc_cidr
  enable_dns_hostnames = true

  tags = { Name = "point-pro-${var.environment}" }
}

resource "aws_internet_gateway" "main" {
  vpc_id = aws_vpc.main.id

  tags = { Name = "point-pro-${var.environment}" }
}

# ---- 公有子網路：路由表有一條通往 internet gateway 的路，這就是「公有」的意思 ----

resource "aws_subnet" "public" {
  vpc_id            = aws_vpc.main.id
  availability_zone = local.azs[0]
  cidr_block        = cidrsubnet(var.vpc_cidr, 8, 0) # 10.0.0.0/24

  tags = { Name = "point-pro-${var.environment}-public" }
}

resource "aws_route_table" "public" {
  vpc_id = aws_vpc.main.id

  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.main.id
  }

  tags = { Name = "point-pro-${var.environment}-public" }
}

resource "aws_route_table_association" "public" {
  subnet_id      = aws_subnet.public.id
  route_table_id = aws_route_table.public.id
}

# ---- 私有子網路：路由表沒有任何對外的路，網際網路連不進來，也連不出去 ----

resource "aws_subnet" "private" {
  count = length(local.azs)

  vpc_id            = aws_vpc.main.id
  availability_zone = local.azs[count.index]
  cidr_block        = cidrsubnet(var.vpc_cidr, 8, 10 + count.index) # 10.0.10.0/24、10.0.11.0/24

  tags = { Name = "point-pro-${var.environment}-private-${count.index + 1}" }
}

resource "aws_route_table" "private" {
  vpc_id = aws_vpc.main.id

  tags = { Name = "point-pro-${var.environment}-private" }
}

resource "aws_route_table_association" "private" {
  count = length(local.azs)

  subnet_id      = aws_subnet.private[count.index].id
  route_table_id = aws_route_table.private.id
}

# ---- 安全群組：每台機器自己的防火牆，預設全部擋掉，只列出允許的連線 ----
# description 會送到 AWS，只能用英文。

# EC2：只接受 CloudFront 從 VPC 內部連進來（規則在 cdn.tf），網際網路與 SSH 都不開。
# 管理用 SSM，由主機主動連出去，不需要開 port。
resource "aws_security_group" "app" {
  name        = "point-pro-${var.environment}-app"
  description = "Application server. Only reachable from CloudFront, managed through SSM."
  vpc_id      = aws_vpc.main.id

  tags = { Name = "point-pro-${var.environment}-app" }
}

resource "aws_vpc_security_group_egress_rule" "app_all" {
  security_group_id = aws_security_group.app.id
  description       = "Outbound to ECR, SSM, package repositories and RDS"
  ip_protocol       = "-1" # 所有協定與 port
  cidr_ipv4         = "0.0.0.0/0"
}

# RDS：只接受掛著上面那個安全群組的機器。用群組而不是 IP 當來源，EC2 重建換了 IP 也不用改。
# 沒有連出規則：資料庫不需要主動連到任何地方。
resource "aws_security_group" "db" {
  name        = "point-pro-${var.environment}-db"
  description = "PostgreSQL. Only reachable from the application server."
  vpc_id      = aws_vpc.main.id

  tags = { Name = "point-pro-${var.environment}-db" }
}

resource "aws_vpc_security_group_ingress_rule" "db_from_app" {
  security_group_id            = aws_security_group.db.id
  description                  = "PostgreSQL from the application server"
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  referenced_security_group_id = aws_security_group.app.id
}
