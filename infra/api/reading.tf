resource "aws_dynamodb_table" "reading_records" {
  name         = "reading-room-reading-records"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "shelfId"
  range_key    = "userBookId"

  attribute {
    name = "shelfId"
    type = "S"
  }

  attribute {
    name = "userBookId"
    type = "S"
  }
}

resource "aws_dynamodb_table" "reading_posts" {
  name         = "reading-room-reading-posts"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "shelfId"
  range_key    = "postKey"

  attribute {
    name = "shelfId"
    type = "S"
  }

  attribute {
    name = "postKey"
    type = "S"
  }
}

resource "aws_dynamodb_table" "request_dedup" {
  name         = "reading-room-request-dedup"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "scopeKey"
  range_key    = "requestId"

  attribute {
    name = "scopeKey"
    type = "S"
  }

  attribute {
    name = "requestId"
    type = "S"
  }
}

resource "aws_iam_role_policy" "reading_access" {
  name = "reading-room-reading-access"
  role = aws_iam_role.lambda.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = ["dynamodb:GetItem", "dynamodb:PutItem", "dynamodb:Query"]
        Resource = [
          aws_dynamodb_table.reading_records.arn,
          aws_dynamodb_table.reading_posts.arn,
        ]
      },
      {
        Effect   = "Allow"
        Action   = ["dynamodb:GetItem", "dynamodb:PutItem"]
        Resource = aws_dynamodb_table.request_dedup.arn
      },
    ]
  })
}
