# Free Deployment Guide for Google Maps Scraper

This guide covers multiple free deployment options for the Google Maps Scraper application.

## Prerequisites

- GitHub account (for most platforms)
- Application code pushed to a GitHub repository

---

## Option 1: Render.com (Recommended - Easiest)

**Free Tier**: 750 hours/month, 512MB RAM, Persistent disk

### Steps:

1. **Sign up** at [render.com](https://render.com) (free with GitHub)

2. **Create a new Web Service**:
   - Connect your GitHub repository
   - Name: `google-maps-scraper`
   - Environment: `Go`
   - Build Command: `go build -o google-maps-scraper .`
   - Start Command: `./google-maps-scraper -web -addr $PORT -data-folder /opt/render/project/src/webdata`

3. **Add Persistent Disk** (for SQLite database):
   - Go to your service → Settings → Persistent Disk
   - Create disk: `scraper-data`
   - Mount path: `/opt/render/project/src/webdata`
   - Size: 1GB (free tier)

4. **Environment Variables** (if needed):
   - `PORT`: Auto-set by Render
   - `DATA_FOLDER`: `/opt/render/project/src/webdata`

5. **Deploy**: Click "Create Web Service"

**Note**: Render free tier spins down after 15 minutes of inactivity. First request may take ~30 seconds to wake up.

---

## Option 2: Fly.io (Best for Always-On)

**Free Tier**: 3 shared-cpu VMs, 3GB persistent volumes, 160GB outbound data

### Steps:

1. **Install Fly CLI**:
   ```bash
   curl -L https://fly.io/install.sh | sh
   ```

2. **Login**:
   ```bash
   fly auth login
   ```

3. **Initialize** (if not using fly.toml):
   ```bash
   fly launch
   ```
   - App name: `google-maps-scraper`
   - Region: Choose closest (e.g., `iad` for US East)
   - PostgreSQL: No
   - Redis: No

4. **Create Persistent Volume**:
   ```bash
   fly volumes create scraper_data --size 1 --region iad
   ```

5. **Update fly.toml** (already created):
   - Mount the volume to `/app/webdata`

6. **Deploy**:
   ```bash
   fly deploy
   ```

**Note**: Fly.io free tier keeps apps running but with resource limits.

---

## Option 3: Railway.app

**Free Tier**: $5 credit/month (enough for small apps)

### Steps:

1. **Sign up** at [railway.app](https://railway.app) (GitHub login)

2. **New Project** → Deploy from GitHub repo

3. **Configure**:
   - Build Command: `go build -o google-maps-scraper .`
   - Start Command: `./google-maps-scraper -web -addr $PORT -data-folder /app/webdata`

4. **Add Volume** (for persistent storage):
   - Settings → Volumes → Create Volume
   - Mount: `/app/webdata`

5. **Deploy**: Railway auto-deploys on git push

---

## Option 4: Google Cloud Run (Serverless)

**Free Tier**: 2 million requests/month, 360,000 GB-seconds

### Steps:

1. **Install gcloud CLI**:
   ```bash
   # macOS
   brew install google-cloud-sdk
   ```

2. **Login and set project**:
   ```bash
   gcloud auth login
   gcloud config set project YOUR_PROJECT_ID
   ```

3. **Build and deploy**:
   ```bash
   gcloud run deploy google-maps-scraper \
     --source . \
     --platform managed \
     --region us-central1 \
     --allow-unauthenticated \
     --memory 512Mi \
     --timeout 300 \
     --set-env-vars DATA_FOLDER=/tmp/webdata
   ```

**Note**: Cloud Run is serverless - containers stop when idle. SQLite may not persist between requests. Consider Cloud SQL for production.

---

## Option 5: Self-Hosting (Free but requires server)

### Option 5a: Oracle Cloud Always Free

**Free Tier**: 2 VMs (1/8 OCPU, 1GB RAM each), 200GB storage

1. **Sign up** at [oracle.com/cloud](https://www.oracle.com/cloud/free/)
2. **Create VM** (Ubuntu 22.04)
3. **SSH and install**:
   ```bash
   # Install Go
   wget https://go.dev/dl/go1.21.linux-amd64.tar.gz
   sudo tar -C /usr/local -xzf go1.21.linux-amd64.tar.gz
   export PATH=$PATH:/usr/local/go/bin
   
   # Install Playwright dependencies
   sudo apt update
   sudo apt install -y chromium-browser
   
   # Clone and build
   git clone YOUR_REPO_URL
   cd google-maps-scraper
   go build -o google-maps-scraper .
   
   # Run with systemd
   sudo nano /etc/systemd/system/scraper.service
   ```
   
4. **Create systemd service** (`/etc/systemd/system/scraper.service`):
   ```ini
   [Unit]
   Description=Google Maps Scraper
   After=network.target
   
   [Service]
   Type=simple
   User=ubuntu
   WorkingDirectory=/home/ubuntu/google-maps-scraper
   ExecStart=/home/ubuntu/google-maps-scraper/google-maps-scraper -web -addr :8080 -data-folder /home/ubuntu/webdata
   Restart=always
   
   [Install]
   WantedBy=multi-user.target
   ```
   
5. **Start service**:
   ```bash
   sudo systemctl enable scraper
   sudo systemctl start scraper
   ```

### Option 5b: Free VPS Alternatives

- **Oracle Cloud Always Free** (2 VMs, 1GB RAM each)
- **Google Cloud Free Tier** (f1-micro instance)
- **AWS Free Tier** (t2.micro for 12 months)
- **Azure Free Tier** (B1S for 12 months)

---

## Option 6: Docker + Free Hosting

### Using Docker Hub + Any Docker Host

1. **Build and push to Docker Hub**:
   ```bash
   docker build -t YOUR_USERNAME/google-maps-scraper .
   docker push YOUR_USERNAME/google-maps-scraper
   ```

2. **Deploy on any free Docker host**:
   - **Fly.io** (supports Docker)
   - **Railway** (supports Docker)
   - **Render** (supports Docker)

---

## Important Considerations

### Database Persistence

- **SQLite** works for single-instance deployments
- For multi-instance (scaling), consider:
  - PostgreSQL (free tiers available)
  - Cloud SQL (Google Cloud)
  - Railway PostgreSQL (free tier)

### Playwright/Browser Requirements

- Most platforms require Chromium in the Docker image
- Self-hosting: Install Chromium on the server
- Some platforms may need custom buildpacks

### Environment Variables

Set these if needed:
- `DATA_FOLDER`: Path to store CSV files and database
- `PORT`: Server port (usually auto-set by platform)

### Cost Optimization

1. **Use persistent volumes** for data (not ephemeral storage)
2. **Enable auto-sleep** on Render (free tier)
3. **Monitor usage** to stay within free tier limits
4. **Use CDN** for static assets (optional)

---

## Recommended: Render.com

**Why Render?**
- ✅ Easiest setup
- ✅ Free persistent disk
- ✅ Auto-deploy from GitHub
- ✅ Good documentation
- ⚠️ Spins down after 15 min (first request slower)

**Quick Start**:
1. Push code to GitHub
2. Connect repo to Render
3. Use the `render.yaml` config (already created)
4. Deploy!

---

## Troubleshooting

### "Port already in use"
- Use `$PORT` environment variable (platform sets it)

### "Database locked"
- SQLite doesn't work well with multiple instances
- Use single instance or switch to PostgreSQL

### "Chromium not found"
- Ensure Chromium is in Docker image
- Or install on server for self-hosting

### "Out of memory"
- Reduce concurrency in config
- Upgrade to paid tier if needed

---

## Next Steps

1. Choose a platform
2. Push code to GitHub
3. Follow platform-specific steps above
4. Test the deployment
5. Set up custom domain (optional, some platforms provide free subdomain)
