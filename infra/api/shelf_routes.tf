resource "aws_apigatewayv2_route" "create_shelf" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "POST /api/shelves"
  target    = "integrations/${aws_apigatewayv2_integration.lambda.id}"

  authorization_type   = "JWT"
  authorizer_id        = aws_apigatewayv2_authorizer.readers.id
  authorization_scopes = ["reading-room/access"]
}

resource "aws_lambda_permission" "create_shelf" {
  statement_id  = "AllowCreateShelfFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"

  source_arn = "${aws_apigatewayv2_api.api.execution_arn}/*/POST/api/shelves"
}

resource "aws_apigatewayv2_route" "get_shelf" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "GET /api/shelves/{shelfId}"
  target    = "integrations/${aws_apigatewayv2_integration.lambda.id}"

  authorization_type   = "JWT"
  authorizer_id        = aws_apigatewayv2_authorizer.readers.id
  authorization_scopes = ["reading-room/access"]
}

resource "aws_lambda_permission" "get_shelf" {
  statement_id  = "AllowGetShelfFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"

  source_arn = "${aws_apigatewayv2_api.api.execution_arn}/*/GET/api/shelves/*"
}

resource "aws_apigatewayv2_route" "list_shelves" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "GET /api/shelves"
  target    = "integrations/${aws_apigatewayv2_integration.lambda.id}"

  authorization_type   = "JWT"
  authorizer_id        = aws_apigatewayv2_authorizer.readers.id
  authorization_scopes = ["reading-room/access"]
}

resource "aws_lambda_permission" "list_shelves" {
  statement_id  = "AllowListShelvesFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"

  source_arn = "${aws_apigatewayv2_api.api.execution_arn}/*/GET/api/shelves"
}

resource "aws_apigatewayv2_route" "shelf_books" {
  for_each  = toset(["GET", "POST"])
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "${each.key} /api/shelves/{shelfId}/books"
  target    = "integrations/${aws_apigatewayv2_integration.lambda.id}"

  authorization_type   = "JWT"
  authorizer_id        = aws_apigatewayv2_authorizer.readers.id
  authorization_scopes = ["reading-room/access"]
}

resource "aws_lambda_permission" "shelf_books" {
  for_each      = toset(["GET", "POST"])
  statement_id  = "AllowShelfBooks${each.key}FromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.api.execution_arn}/*/${each.key}/api/shelves/*/books"
}

resource "aws_apigatewayv2_route" "delete_shelf" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "DELETE /api/shelves/{shelfId}"
  target    = "integrations/${aws_apigatewayv2_integration.lambda.id}"

  authorization_type   = "JWT"
  authorizer_id        = aws_apigatewayv2_authorizer.readers.id
  authorization_scopes = ["reading-room/access"]

  depends_on = [aws_lambda_permission.delete_shelf]
}

resource "aws_lambda_permission" "delete_shelf" {
  statement_id  = "AllowDeleteShelfFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.api.execution_arn}/*/DELETE/api/shelves/*"
}

resource "aws_apigatewayv2_route" "delete_shelf_book" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "DELETE /api/shelves/{shelfId}/books/{bookId}"
  target    = "integrations/${aws_apigatewayv2_integration.lambda.id}"

  authorization_type   = "JWT"
  authorizer_id        = aws_apigatewayv2_authorizer.readers.id
  authorization_scopes = ["reading-room/access"]

  depends_on = [aws_lambda_permission.delete_shelf_book]
}

resource "aws_lambda_permission" "delete_shelf_book" {
  statement_id  = "AllowDeleteShelfBookFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.api.execution_arn}/*/DELETE/api/shelves/*/books/*"
}
