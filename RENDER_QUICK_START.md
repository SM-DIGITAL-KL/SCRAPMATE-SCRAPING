# Quick Deploy to Render.com

## Your Render API Key
```
rnd_Y8quaFu0f3v3huc8M7JOz0FP7Til
```

## 🚀 Fastest Way to Deploy

### Option 1: Via Render Dashboard (Recommended)

1. **Go to [Render Dashboard](https://dashboard.render.com)**

2. **Click "New +" → "Web Service"**

3. **Connect GitHub Repository:**
   - Click "Connect account" if not connected
   - Select your repository
   - Render will auto-detect the `render.yaml` file

4. **Configure Service:**
   - **Name:** `google-maps-scraper`
   - **Region:** Choose closest to you
   - **Branch:** `main` or `master`
   - **Root Directory:** `/` (root)
   - **Environment:** `Go`
   - **Build Command:** `go build -o google-maps-scraper .`
   - **Start Command:** `./google-maps-scraper -web -addr $PORT -data-folder /opt/render/project/src/webdata`
   - **Plan:** `Free`

5. **Add Persistent Disk:**
   - Scroll to "Persistent Disk" section
   - Click "Add Disk"
   - **Name:** `scraper-data`
   - **Mount Path:** `/opt/render/project/src/webdata`
   - **Size:** `1GB`

6. **Environment Variables (if needed):**
   - `PORT` - Auto-set by Render
   - `DATA_FOLDER` - `/opt/render/project/src/webdata`

7. **Click "Create Web Service"**

8. **Wait for deployment** (5-10 minutes for first build)

9. **Your app will be live at:** `https://google-maps-scraper.onrender.com`

---

### Option 2: Using render.yaml (Auto-config)

If you push your code to GitHub with the `render.yaml` file:

1. **Push to GitHub:**
   ```bash
   git add .
   git commit -m "Add Render deployment config"
   git push origin main
   ```

2. **Go to Render Dashboard**

3. **New + → Blueprint**

4. **Connect your GitHub repo**

5. **Render will auto-detect `render.yaml` and configure everything!**

---

## 🔧 Manual API Deployment (Advanced)

If you want to use the API directly:

```bash
export RENDER_API_KEY=rnd_Y8quaFu0f3v3huc8M7JOz0FP7Til
./deploy-render.sh
```

**Note:** The API method is more complex. Using the dashboard is recommended.

---

## 📝 Important Notes

1. **Free Tier Limits:**
   - Spins down after 15 minutes of inactivity
   - First request after spin-down takes ~30 seconds
   - 750 hours/month free

2. **Data Persistence:**
   - Use Persistent Disk for SQLite database
   - Data survives deployments

3. **Auto-Deploy:**
   - Enable "Auto-Deploy" in settings
   - Deploys automatically on every git push

4. **Custom Domain:**
   - Settings → Custom Domains
   - Add your domain (free)

---

## ✅ After Deployment

Your app will be accessible at:
- **URL:** `https://google-maps-scraper.onrender.com`
- **Accessible from anywhere in the world!**

---

## 🐛 Troubleshooting

- **Build fails:** Check build logs in Render dashboard
- **App won't start:** Check start command and logs
- **Data lost:** Ensure persistent disk is mounted correctly
- **Slow first request:** Normal on free tier (spins up from sleep)

---

## 🔄 Update Your App

Just push to GitHub:
```bash
git add .
git commit -m "Update app"
git push origin main
```

Render will auto-deploy if auto-deploy is enabled!
