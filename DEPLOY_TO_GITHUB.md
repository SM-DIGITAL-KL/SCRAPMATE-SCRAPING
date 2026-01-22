# Deploy Google Maps Scraper for Public Access

GitHub Pages **cannot** host this application because it's a server application (not static files). However, you can deploy it to free hosting services that will make it accessible from anywhere.

## 🚀 Quick Deploy Options (Free)

### Option 1: Render.com (Recommended - Easiest)

**Steps:**

1. **Push your code to GitHub:**
   ```bash
   git add .
   git commit -m "Ready for deployment"
   git push origin main
   ```

2. **Sign up at [render.com](https://render.com)** (free with GitHub)

3. **Create a new Web Service:**
   - Click "New +" → "Web Service"
   - Connect your GitHub repository
   - Select your repository
   - Render will detect the `render.yaml` file automatically

4. **Configure:**
   - Name: `google-maps-scraper`
   - Region: Choose closest to you
   - Branch: `main` or `master`
   - Build Command: `go build -o google-maps-scraper .`
   - Start Command: `./google-maps-scraper -web -addr $PORT -data-folder /opt/render/project/src/webdata`

5. **Add Persistent Disk:**
   - Go to Settings → Persistent Disk
   - Create disk: `scraper-data`
   - Mount path: `/opt/render/project/src/webdata`
   - Size: 1GB (free tier)

6. **Deploy:**
   - Click "Create Web Service"
   - Render will build and deploy automatically
   - You'll get a URL like: `https://google-maps-scraper.onrender.com`

**✅ Your app will be accessible from anywhere!**

**Note:** Render free tier spins down after 15 minutes of inactivity. First request may take ~30 seconds to wake up.

---

### Option 2: Fly.io (Always-On)

**Steps:**

1. **Install Fly CLI:**
   ```bash
   curl -L https://fly.io/install.sh | sh
   ```

2. **Login:**
   ```bash
   fly auth login
   ```

3. **Deploy:**
   ```bash
   fly launch
   ```
   - Use existing `fly.toml` config
   - Create volume for data: `fly volumes create scraper_data --size 1`

4. **Get your URL:**
   ```bash
   fly open
   ```

**✅ Your app will be accessible from anywhere!**

---

### Option 3: Railway.app

**Steps:**

1. **Sign up at [railway.app](https://railway.app)** (GitHub login)

2. **New Project** → Deploy from GitHub repo

3. **Railway auto-detects** and deploys

4. **Add Volume** for persistent storage:
   - Settings → Volumes → Create Volume
   - Mount: `/app/webdata`

**✅ Your app will be accessible from anywhere!**

---

## 🔧 Manual GitHub Setup

If you want to use GitHub Actions for deployment:

1. **Push code to GitHub:**
   ```bash
   git init
   git add .
   git commit -m "Initial commit"
   git branch -M main
   git remote add origin https://github.com/YOUR_USERNAME/YOUR_REPO.git
   git push -u origin main
   ```

2. **Set up secrets** (if using GitHub Actions):
   - Go to your repo → Settings → Secrets
   - Add any required API keys

3. **Deploy to one of the platforms above**

---

## 🌐 Custom Domain (Optional)

All platforms above allow you to add a custom domain:

- **Render:** Settings → Custom Domains
- **Fly.io:** `fly certs add yourdomain.com`
- **Railway:** Settings → Domains

---

## 📝 Important Notes

1. **GitHub Pages won't work** - This is a server application, not static files
2. **Free tiers have limits** - Check each platform's free tier limits
3. **Data persistence** - Use persistent volumes/disks for SQLite database
4. **Environment variables** - Set any required env vars in platform settings

---

## 🎯 Recommended: Render.com

**Why Render?**
- ✅ Easiest setup
- ✅ Auto-deploy from GitHub
- ✅ Free persistent disk
- ✅ Good documentation
- ⚠️ Spins down after 15 min (first request slower)

**Quick Start:**
1. Push code to GitHub
2. Sign up at render.com
3. Connect repo
4. Use `render.yaml` config
5. Deploy!

Your app will be live at: `https://your-app.onrender.com`
