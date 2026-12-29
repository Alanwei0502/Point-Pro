output "instance_id" {
  value = aws_instance.app.id
}

output "db" {
  value = {
    address            = aws_db_instance.main.address
    name               = aws_db_instance.main.db_name
    username           = aws_db_instance.main.username
    password_parameter = aws_ssm_parameter.db_password.name
  }
}

output "metric_namespace" {
  value = local.metric_namespace
}
