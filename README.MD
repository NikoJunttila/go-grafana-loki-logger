# Go + Grafana + Loki Logging Setup

A complete local development setup for centralized logging with Go, Grafana, and Loki.

## Quick Start

1. **Start the logging stack**:
   ```bash
   chmod +x setup.sh
   ./setup.sh
   ```

2. **Test logging**:
   ```bash
   go run main.go
   ```

3. **View logs in Grafana**:
   - Open http://localhost:3000
   - Login: `admin` / `admin123`
   - Go to Explore → Select Loki
   - Try query: `{service="my-go-app"}`

## Architecture

- **Loki**: Log aggregation system (port 3100)
- **Grafana**: Log visualization and querying (port 3000)
- **Go Application**: Sends structured JSON logs directly to Loki via HTTP

## Files Overview

- `docker-compose.yml` - Docker services configuration
- `loki-config.yml` - Loki configuration
- `grafana-datasources.yml` - Auto-configures Loki as Grafana datasource
- `main.go` - Go logger that sends logs directly to Loki
- `setup.sh` - Setup script

## Usage in Your Go Application

```go
// Setup logger
logger := SetupLokiLogger("your-service-name", "http://localhost:3100")
slog.SetDefault(logger)

// Use structured logging
slog.Info("Server started", "port", 8080)
slog.Error("Database error", "error", err.Error())
slog.Warn("High memory usage", "usage", "85%")
```

## Useful LogQL Queries

- `{service="my-go-app"}` - All logs from your service
- `{service="my-go-app", level="ERROR"}` - Only error logs
- `{service="my-go-app"} |= "database"` - Logs containing "database"
- `rate({service="my-go-app"}[5m])` - Log rate over 5 minutes

## Features

- ✅ Structured JSON logging
- ✅ Direct HTTP transport to Loki
- ✅ Fallback to local files if Loki is unavailable
- ✅ Auto-configured Grafana dashboard
- ✅ Service-based log organization
- ✅ Multiple log levels (DEBUG, INFO, WARN, ERROR)

## Troubleshooting

**Services not starting?**
```bash
docker compose -f docker-compose.yml logs
```

**Can't connect to Loki?**
- Check if Loki is running: `curl http://localhost:3100/ready`
- Logs will fallback to `logs/app.log` file

**No logs in Grafana?**
- Verify Loki datasource is configured
- Check if your Go app is running and generating logs
- Try the query `{service="my-go-app"}` in Grafana Explore

## Stopping Services

```bash
docker compose -f docker-compose.yml down
```

## Alternative: File-based Logging with Promtail

For production environments, consider using Promtail for more robust log shipping. See the full `docker-compose.yml` and `promtail-config.yml` files for a file-based approach with automatic log rotation and retry logic.
