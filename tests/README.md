# Cross-service tests

Keep unit and service-specific tests with their owning code:

- Go tests: `backend/go-api/**/*_test.go`
- Python tests: `backend/python-service/tests/`
- Frontend checks: `npm --prefix frontend run lint` and `npm --prefix frontend run build`

Add cross-service smoke tests here when API contracts and expected workflows are implemented. The health endpoints are starter checks, not end-to-end care workflows.
