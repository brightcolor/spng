# REST API

Everything the web interface does goes through the API under `/api/v1`. The machine-readable description is
[openapi.yaml](https://spng.dev/docs/openapi.yaml) (OpenAPI 3.1); tools such as Swagger UI, Insomnia or a client
generator read it.

## Signing in

```sh
curl -c jar -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"..."}' https://spng.example.org/api/v1/session
curl -b jar https://spng.example.org/api/v1/targets
```

With two-step sign-in the first request answers `totp_required`; send it again with `"code"`.

## Rules

- `POST`, `PUT` and `PATCH` need `Content-Type: application/json`, also without a body. The upload of an RRD file
  uses `application/octet-stream`.
- A body with a field the call does not know, or with a value of the wrong type, is refused with status 400 and the
  code `unknown_field` or `wrong_type`, so that a typing mistake is noticed (since version @@VERSION@@). A value that
  breaks a rule, for example a number out of range, answers 422.
- Adding a check that measures exactly the same as another check of the host answers 409 with `duplicate_check`.
- An error carries `error.code`, `error.message` and `error.hint`: what happened and what to do.
- Satellites sign in with their own token (`Authorization: Bearer ...`) and use only the `/api/v1/agent/` paths.
