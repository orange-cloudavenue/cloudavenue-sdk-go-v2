---
created: 2026-12-09T09:47:12 (UTC +01:00)
source: https://developer.orange.com/common-errors
---

# Orange API gateway common errors – Orange Developer

##

| HTTP status code | Reason | Response model |
| --- | --- | --- |
| 400 | List of supported error codes: - 20: Invalid URL parameter value - 21: Missing body - 22: Invalid body - 23: Missing body field - 24: Invalid body field - 25: Missing header - 26: Invalid header value - 27: Missing query-string parameter - 28: Invalid query-string parameter value | ``` { "code": 28, "message": "Invalid query-string parameter value", "description": "One or more query-string parameters contain invalid values." } ``` |
| 401 | List of supported error codes: - 40: Missing credentials - 41: Invalid credentials - 42: Expired credentials | ``` { "code": 42, "message": "Expired credentials", "description": "The requested service needs credentials, and the ones provided were out-of-date." } ``` |
| 403 | List of supported error codes: - 50: Access denied - 51: Forbidden requester - 52: Forbidden user - 53: Too many requests | ``` { "code": 53, "message": "Too many requests", "description": "The application has made too many calls and has exceeded the rate limit for this service." } ``` |
| 404 | List of supported error codes: - 60: Resource not found | ``` { "code": 60, "message": "Resource not found", "description": "The requested URI or the requested resource does not exist." } ``` |
| 405 | List of supported error codes: - 61: Method not allowed | ``` { "code": 61, "message": "Method not allowed", "description": "The URI does not support the requested method. The available methods should be set in the response header 'Allow'" } ``` |
| 406 | List of supported error codes: - 62: Not acceptable | ``` { "code": 62, "message": "Not acceptable", "description": "The Accept incoming header does not match any available content-type." } ``` |
| 408 | List of supported error codes: - 63: Request time-out | ``` { "code": 63, "message": "Request time-out", "description": "The server timed out waiting for the incoming request." } ``` |
| 409 | List of supported error codes: - 69: Conflict | ``` { "code": 69, "message": "Conflict", "description": "The request could not be completed due to a conflict with the current state of the resource." } ``` |
| 411 | List of supported error codes: - 64: Length required | ``` { "code": 64, "message": "Length required", "description": "The request did not specify a Content-Length header, which is required by the requested resource." } ``` |
| 412 | List of supported error codes: - 65: Precondition failed | ``` { "code": 65, "message": "Precondition failed", "description": "One of the precondition request headers (aka. 'If-None-Match', 'If-Match', 'If-Modified-Since', and 'If-Unmodified-Since') failed to match." } ``` |
| 413 | List of supported error codes: - 66: Request entity too large | ``` { "code": 66, "message": "Request entity too large", "description": "The body of the request/response (PATCH, POST and PUT methods) is larger than the server is willing or able to process." } ``` |
| 414 | List of supported error codes: - 67: Request-URI too long | ``` { "code": 67, "message": "Request-URI too long", "description": "The URI provided was too long for the server to process." } ``` |
| 415 | List of supported error codes: - 68: Unsupported Media Type | ``` { "code": 68, "message": "Unsupported Media Type", "description": "The format of the posted body is not supported by the endpoint." } ``` |
| 429 | List of supported error codes: - 53: Too many requests | ``` { "code": 53, "message": "Too many requests", "description": "The application has made too many calls and has exceeded the rate limit for this service." } ``` |
| 500 | List of supported error codes: - 1: Internal error | ``` { "code": 1, "message": "Internal error", "description": "Generic failure message, used if no more precise code can be provided." } ``` |
| 502 | List of supported error codes: - 1: Internal error - 3: Bad gateway | ``` { "code": 1, "message": "Bad gateway", "description": "A runtime execution error occurs (RaiseFault)." } ``` |
| 503 | List of supported error codes: - 5: The service is temporarily unavailable - 6: Orange API is over capacity, retry later ! | ``` { "code": 6, "message": "Orange API is over capacity, retry later !", "description": "The service faces too much requests and can not handle the call." } ``` |
| 504 | List of supported error codes: - 6: Gateway timeout | ``` { "code": 6, "message": "Gateway timeout", "description": "No response was received in time from a backend server acting as gateway or proxy." } ``` |