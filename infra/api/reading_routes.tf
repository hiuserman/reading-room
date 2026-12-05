resource "aws_lambda_permission" "create_post" {
  statement_id  = "AllowCreatePostFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.api.execution_arn}/*/POST/api/shelves/*/posts"
}

resource "aws_apigatewayv2_route" "create_post" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "POST /api/shelves/{shelfId}/posts"
  target    = "integrations/${aws_apigatewayv2_integration.lambda.id}"

  authorization_type   = "JWT"
  authorizer_id        = aws_apigatewayv2_authorizer.readers.id
  authorization_scopes = ["reading-room/access"]

  depends_on = [aws_lambda_permission.create_post]
}

resource "aws_lambda_permission" "list_reading" {
  statement_id  = "AllowListReadingFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.api.execution_arn}/*/GET/api/shelves/*/reading"
}

resource "aws_apigatewayv2_route" "list_reading" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "GET /api/shelves/{shelfId}/reading"
  target    = "integrations/${aws_apigatewayv2_integration.lambda.id}"

  authorization_type   = "JWT"
  authorizer_id        = aws_apigatewayv2_authorizer.readers.id
  authorization_scopes = ["reading-room/access"]

  depends_on = [aws_lambda_permission.list_reading]
}