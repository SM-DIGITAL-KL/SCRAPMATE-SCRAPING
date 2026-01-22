#!/bin/bash
# Deploy to Render.com using API

set -e

# Render API Configuration
RENDER_API_KEY="${RENDER_API_KEY:-rnd_Y8quaFu0f3v3huc8M7JOz0FP7Til}"
RENDER_API_URL="https://api.render.com/v1"
SERVICE_NAME="google-maps-scraper"
GITHUB_REPO="${GITHUB_REPO:-}"  # Set this to your GitHub repo URL

echo "🚀 Deploying to Render.com"
echo "Service Name: $SERVICE_NAME"
echo ""

# Check if curl is available
if ! command -v curl &> /dev/null; then
    echo "❌ curl not found. Please install curl first."
    exit 1
fi

# Function to make API calls
render_api() {
    local method=$1
    local endpoint=$2
    local data=$3
    
    if [ -n "$data" ]; then
        curl -s -X "$method" \
            -H "Authorization: Bearer $RENDER_API_KEY" \
            -H "Content-Type: application/json" \
            -d "$data" \
            "$RENDER_API_URL$endpoint"
    else
        curl -s -X "$method" \
            -H "Authorization: Bearer $RENDER_API_KEY" \
            -H "Content-Type: application/json" \
            "$RENDER_API_URL$endpoint"
    fi
}

# Check if service exists
echo "🔍 Checking if service exists..."
SERVICE_RESPONSE=$(render_api GET "/services?name=$SERVICE_NAME")
SERVICE_ID=$(echo "$SERVICE_RESPONSE" | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)

if [ -n "$SERVICE_ID" ]; then
    echo "✅ Service found: $SERVICE_ID"
    echo "🔄 Service already exists. To update, use Render dashboard or push to GitHub."
    echo ""
    echo "📝 Next steps:"
    echo "   1. Go to https://dashboard.render.com"
    echo "   2. Find your service: $SERVICE_NAME"
    echo "   3. Connect your GitHub repository for auto-deploy"
    echo "   4. Or manually deploy using the dashboard"
    exit 0
fi

# If service doesn't exist, provide instructions
echo "📝 Service not found. Creating via Render dashboard is recommended."
echo ""
echo "✅ Quick Setup Steps:"
echo ""
echo "1. Go to https://dashboard.render.com"
echo "2. Click 'New +' → 'Web Service'"
echo "3. Connect your GitHub repository"
echo "4. Use these settings:"
echo ""
echo "   Name: $SERVICE_NAME"
echo "   Environment: Go"
echo "   Build Command: go build -o google-maps-scraper ."
echo "   Start Command: ./google-maps-scraper -web -addr \$PORT -data-folder /opt/render/project/src/webdata"
echo "   Plan: Free"
echo ""
echo "5. Add Persistent Disk:"
echo "   - Name: scraper-data"
echo "   - Mount Path: /opt/render/project/src/webdata"
echo "   - Size: 1GB"
echo ""
echo "6. Click 'Create Web Service'"
echo ""
echo "📋 Or use the render.yaml file (if you push to GitHub):"
echo "   Render will auto-detect and use the render.yaml configuration"
echo ""
echo "🔑 Your Render API Key is set: ${RENDER_API_KEY:0:10}..."
