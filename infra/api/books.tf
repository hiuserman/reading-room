resource "aws_dynamodb_table" "shelf_books" {
  name         = "reading-room-shelf-books"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "shelfId"
  range_key    = "bookId"

  attribute {
    name = "shelfId"
    type = "S"
  }

  attribute {
    name = "bookId"
    type = "S"
  }
}

resource "aws_iam_role_policy" "books_access" {
  name = "reading-room-books-access"
  role = aws_iam_role.lambda.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["dynamodb:PutItem", "dynamodb:Query", "dynamodb:GetItem", "dynamodb:DeleteItem"]
      Resource = aws_dynamodb_table.shelf_books.arn
    }]
  })
}
