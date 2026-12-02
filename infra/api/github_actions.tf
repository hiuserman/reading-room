locals {
  frontend_bucket_name     = "reading-room-web-514c7a3cbd15a803ecd0a1ff18"
  frontend_distribution_id = "E2TRVGVTFL9PJI"
}

# GitHub ActionsからAWSへ短時間の認証情報で接続する
resource "aws_iam_openid_connect_provider" "github_actions" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
}

# mainへのpushで実行されるCIだけがこのロールを引き受けられる
resource "aws_iam_role" "frontend_deploy" {
  name = "reading-room-frontend-deploy"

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

# 静的サイトの差し替えと、この配信先のキャッシュ更新だけを許可する
resource "aws_iam_role_policy" "frontend_deploy" {
  name = "reading-room-frontend-deploy"
  role = aws_iam_role.frontend_deploy.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect   = "Allow"
        Action   = ["s3:ListBucket", "s3:GetBucketLocation"]
        Resource = "arn:aws:s3:::${local.frontend_bucket_name}"
      },
      {
        Effect   = "Allow"
        Action   = ["s3:PutObject", "s3:DeleteObject"]
        Resource = "arn:aws:s3:::${local.frontend_bucket_name}/*"
      },
      {
        Effect   = "Allow"
        Action   = ["cloudfront:CreateInvalidation"]
        Resource = "arn:aws:cloudfront::${data.aws_caller_identity.current.account_id}:distribution/${local.frontend_distribution_id}"
      },
    ]
  })
}

data "aws_caller_identity" "current" {}

output "frontend_deploy_role_arn" {
  value = aws_iam_role.frontend_deploy.arn
}
