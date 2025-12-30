# End-to-End Tests

This directory contains end-to-end (e2e) tests that test the DNS backend against a real Pi-hole instance running in Docker.

## Prerequisites

- Docker and Docker Compose installed
- Ports 8080, 8053 available (or modify `docker-compose.test.yml`)
- Go 1.21+ (managed via mise)

## Running E2E Tests

### Quick Start

```bash
# Run all e2e tests
make test-e2e

# Or run directly
go test -tags=e2e -v -timeout 10m ./e2e_test.go
```

### What the Tests Do

1. **Start Pi-hole**: Automatically starts a Pi-hole container using Docker Compose
2. **Wait for Ready**: Waits for Pi-hole to be fully initialized
3. **Get API Token**: Authenticates and retrieves the API token
4. **Run Tests**: Executes all e2e test cases
5. **Cleanup**: Stops and removes the Pi-hole container

### Test Cases

The e2e tests cover:

- ✅ Health check against real Pi-hole
- ✅ Create and retrieve A records
- ✅ Create and retrieve AAAA records
- ✅ Update existing records
- ✅ Delete records
- ✅ Idempotent delete (delete non-existent record)
- ✅ HTTP endpoint integration

### Manual Testing

If you want to manually test against a running Pi-hole:

```bash
# Start Pi-hole
docker-compose -f docker-compose.test.yml up -d

# Wait for it to be ready
docker-compose -f docker-compose.test.yml ps

# Get the API token (you'll need to login via web UI at http://localhost:8080)
# Password: testpassword

# Set token and run tests
export PIHOLE_TEST_TOKEN="your-token-here"
go test -tags=e2e -v ./e2e_test.go

# Cleanup
docker-compose -f docker-compose.test.yml down -v
```

### Troubleshooting

**Pi-hole won't start:**
- Check if ports 8080 and 8053 are available
- Check Docker logs: `docker-compose -f docker-compose.test.yml logs`
- Ensure Docker has sufficient resources

**Token retrieval fails:**
- Wait longer for Pi-hole to initialize (may take 30-60 seconds)
- Check Pi-hole logs: `docker logs pihole-test`
- Try accessing http://localhost:8080/admin in a browser

**Tests timeout:**
- Increase timeout: `go test -tags=e2e -timeout 20m`
- Check network connectivity between test and Pi-hole
- Verify Pi-hole health: `curl http://localhost:8080/admin/api.php?version`

### CI/CD Integration

For CI/CD pipelines, you can set the token via environment variable:

```yaml
env:
  PIHOLE_TEST_TOKEN: ${{ secrets.PIHOLE_TEST_TOKEN }}
```

The tests will use this token instead of attempting to retrieve it automatically.

### Test Data

Test data is stored in `test-data/` directory and is automatically cleaned up when containers are removed. The directory is gitignored to avoid committing Pi-hole configuration files.
