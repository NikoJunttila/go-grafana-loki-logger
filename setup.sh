#!/bin/bash

echo "Setting up Grafana and Loki (simplified version)..."

# Stop any existing containers
docker compose down 2>/dev/null || true

# Start with the simplified setup
echo "Starting services..."
docker compose -f docker-compose.yml up -d

# Wait for services
echo "Waiting for services to start..."
sleep 15

# Check if services are running
if docker compose -f docker-compose.yml ps | grep -q "Up"; then
    echo "✓ Services are running!"
    echo ""
    echo "🎉 Setup complete!"
    echo ""
    echo "Access points:"
    echo "- Grafana: http://localhost:3000 (admin/admin123)"
    echo "- Loki: http://localhost:3100"
    echo ""
    echo "To test logging:"
    echo "1. Run: go run direct_loki_logger.go"
    echo "2. Go to Grafana > Explore > Select Loki"
    echo "3. Try query: {service=\"my-go-app\"}"
    echo ""
    echo "Your Go application will send logs directly to Loki!"
else
    echo "❌ Services failed to start. Check logs with:"
    echo "docker-compose -f docker-compose-simple.yml logs"
fi
