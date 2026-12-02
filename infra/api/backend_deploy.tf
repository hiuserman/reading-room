# GitHub ActionsからLambdaのコードだけを更新するためのロール
resource "aws_iam_role" "backend_deploy" {
  name = "reading-room-backend-deploy"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow"
      Principal = {
        Federated = aws_iam_openid_connect_provider.github_actions.arn
      }
      Action = "sts:AssumeRoleWithWebIdentity"
      Condition = {
        StringEquals = {
          "token.actions.githubusercontent.com:aud" = "sts.amazonaws.com"
          "token.actions.githubusercontent.com:sub" = "repo:hiuserman/reading-room:ref:refs/heads/main"
        }
      }
    }]
  })
}

# 配備対象のLambda一つに権限を限定する
resource "aws_iam_role_policy" "backend_deploy" {
  name = "reading-room-backend-deploy"
  role = aws_iam_role.backend_deploy.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["lambda:UpdateFunctionCode", "lambda:GetFunctionConfiguration"]
      Resource = aws_lambda_function.api.arn
    }]
  })
}

output "backend_deploy_role_arn" {
  value = aws_iam_role.backend_deploy.arn
}
