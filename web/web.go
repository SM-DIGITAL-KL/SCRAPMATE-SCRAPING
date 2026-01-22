package web

import (
	"context"
	"embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

//go:embed static
var static embed.FS

type Server struct {
	tmpl map[string]*template.Template
	srv  *http.Server
	svc  *Service
}

func New(svc *Service, addr string) (*Server, error) {
	ans := Server{
		svc:  svc,
		tmpl: make(map[string]*template.Template),
		srv: &http.Server{
			Addr:              addr,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       120 * time.Second,
			MaxHeaderBytes:    1 << 20,
		},
	}

	staticFS, err := fs.Sub(static, "static")
	if err != nil {
		return nil, err
	}

	fileServer := http.FileServer(http.FS(staticFS))
	mux := http.NewServeMux()

	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))
	mux.HandleFunc("/scrape", ans.scrape)
	mux.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		ans.download(w, r)
	})
	mux.HandleFunc("/delete", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		ans.delete(w, r)
	})
	mux.HandleFunc("/jobs", ans.getJobs)
	mux.HandleFunc("/api/v1/geocode", ans.geocode)
	mux.HandleFunc("/", ans.index)

	// api routes
	mux.HandleFunc("/api/docs", ans.redocHandler)
	mux.HandleFunc("/api/v1/jobs", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			ans.apiScrape(w, r)
		case http.MethodGet:
			ans.apiGetJobs(w, r)
		default:
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)
		}
	})

	mux.HandleFunc("/api/v1/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		switch r.Method {
		case http.MethodGet:
			ans.apiGetJob(w, r)
		case http.MethodDelete:
			ans.apiDeleteJob(w, r)
		default:
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)
		}
	})

	mux.HandleFunc("/api/v1/jobs/{id}/download", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		if r.Method != http.MethodGet {
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)

			return
		}

		ans.download(w, r)
	})

	mux.HandleFunc("/api/v1/jobs/{id}/view", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		if r.Method != http.MethodGet {
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)

			return
		}

		ans.viewCSV(w, r)
	})

	mux.HandleFunc("/api/v1/jobs/{id}/send-sms", func(w http.ResponseWriter, r *http.Request) {
		r = requestWithID(r)

		if r.Method != http.MethodPost {
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)

			return
		}

		ans.sendSMS(w, r)
	})

	mux.HandleFunc("/api/v1/test-sms", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)

			return
		}

		ans.testSMS(w, r)
	})

	mux.HandleFunc("/api/v1/sms-credit", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			ans := apiError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}

			renderJSON(w, http.StatusMethodNotAllowed, ans)

			return
		}

		ans.getSMSCredit(w, r)
	})

	handler := securityHeaders(mux)
	ans.srv.Handler = handler

	tmplsKeys := []string{
		"static/templates/index.html",
		"static/templates/job_rows.html",
		"static/templates/job_row.html",
		"static/templates/redoc.html",
	}

	for _, key := range tmplsKeys {
		tmp, err := template.ParseFS(static, key)
		if err != nil {
			return nil, err
		}

		ans.tmpl[key] = tmp
	}

	return &ans, nil
}

func (s *Server) Start(ctx context.Context) error {
	go func() {
		<-ctx.Done()

		err := s.srv.Shutdown(context.Background())
		if err != nil {
			log.Println(err)

			return
		}

		log.Println("server stopped")
	}()

	fmt.Fprintf(os.Stderr, "visit http://localhost%s\n", s.srv.Addr)

	err := s.srv.ListenAndServe()
	if err != nil && err != http.ErrServerClosed {
		return err
	}

	return nil
}

type formData struct {
	Name     string
	MaxTime  string
	Keywords []string
	Language string
	Zoom     int
	FastMode bool
	Radius   int
	Lat      string
	Lon      string
	Depth    int
	Email    bool
	Proxies  []string
}

type ctxKey string

const idCtxKey ctxKey = "id"

func requestWithID(r *http.Request) *http.Request {
	id := r.PathValue("id")
	if id == "" {
		id = r.URL.Query().Get("id")
	}

	// Try to parse as UUID, but if it fails, use the string ID directly
	parsed, err := uuid.Parse(id)
	if err == nil {
		r = r.WithContext(context.WithValue(r.Context(), idCtxKey, parsed))
	} else {
		// For non-UUID IDs (like test-csv-job-001), store as string
		r = r.WithContext(context.WithValue(r.Context(), idCtxKey, id))
	}

	return r
}

func getIDFromRequest(r *http.Request) (string, bool) {
	// Try UUID first
	if id, ok := r.Context().Value(idCtxKey).(uuid.UUID); ok {
		return id.String(), true
	}
	// Try string ID (for non-UUID job IDs)
	if id, ok := r.Context().Value(idCtxKey).(string); ok {
		return id, true
	}
	return "", false
}

//nolint:gocritic // this is used in template
func (f formData) ProxiesString() string {
	return strings.Join(f.Proxies, "\n")
}

//nolint:gocritic // this is used in template
func (f formData) KeywordsString() string {
	return strings.Join(f.Keywords, "\n")
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	tmpl, ok := s.tmpl["static/templates/index.html"]
	if !ok {
		http.Error(w, "missing tpl", http.StatusInternalServerError)

		return
	}

	data := formData{
		Name:     "",
		MaxTime:  "10m",
		Keywords: []string{},
		Language: "en",
		Zoom:     15,
		FastMode: false,
		Radius:   10000,
		Lat:      "0",
		Lon:      "0",
		Depth:    10,
		Email:    false,
	}

	_ = tmpl.Execute(w, data)
}

func (s *Server) scrape(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	err := r.ParseForm()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	newJob := Job{
		ID:     uuid.New().String(),
		Name:   r.Form.Get("name"),
		Date:   time.Now().UTC(),
		Status: StatusPending,
		Data:   JobData{},
	}

	maxTimeStr := r.Form.Get("maxtime")

	maxTime, err := time.ParseDuration(maxTimeStr)
	if err != nil {
		http.Error(w, "invalid max time", http.StatusUnprocessableEntity)

		return
	}

	if maxTime < time.Minute*3 {
		http.Error(w, "max time must be more than 3m", http.StatusUnprocessableEntity)

		return
	}

	newJob.Data.MaxTime = maxTime

	keywordsStr, ok := r.Form["keywords"]
	if !ok {
		http.Error(w, "missing keywords", http.StatusUnprocessableEntity)

		return
	}

	keywords := strings.Split(keywordsStr[0], "\n")
	for _, k := range keywords {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}

		newJob.Data.Keywords = append(newJob.Data.Keywords, k)
	}

	newJob.Data.Lang = r.Form.Get("lang")

	zoomStr := r.Form.Get("zoom")
	if zoomStr == "" {
		// Default zoom if not provided
		newJob.Data.Zoom = 15
	} else {
		newJob.Data.Zoom, err = strconv.Atoi(zoomStr)
		if err != nil {
			http.Error(w, "invalid zoom", http.StatusUnprocessableEntity)

			return
		}

		// Validate zoom range (0-21)
		if newJob.Data.Zoom < 0 || newJob.Data.Zoom > 21 {
			http.Error(w, "zoom must be between 0 and 21", http.StatusUnprocessableEntity)

			return
		}
	}

	if r.Form.Get("fastmode") == "on" {
		newJob.Data.FastMode = true
	}

	newJob.Data.Radius, err = strconv.Atoi(r.Form.Get("radius"))
	if err != nil {
		http.Error(w, "invalid radius", http.StatusUnprocessableEntity)

		return
	}

	newJob.Data.Lat = r.Form.Get("latitude")
	newJob.Data.Lon = r.Form.Get("longitude")

	newJob.Data.Depth, err = strconv.Atoi(r.Form.Get("depth"))
	if err != nil {
		http.Error(w, "invalid depth", http.StatusUnprocessableEntity)

		return
	}

	newJob.Data.Email = r.Form.Get("email") == "on"

	proxies := strings.Split(r.Form.Get("proxies"), "\n")
	if len(proxies) > 0 {
		for _, p := range proxies {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}

			newJob.Data.Proxies = append(newJob.Data.Proxies, p)
		}
	}

	err = newJob.Validate()
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)

		return
	}

	err = s.svc.Create(r.Context(), &newJob)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	// Get SMS status for the new job
	smsStatus, _ := s.svc.GetJobSMSStatus(r.Context(), newJob.ID)
	newJob.SMSStatus = smsStatus

	tmpl, ok := s.tmpl["static/templates/job_row.html"]
	if !ok {
		http.Error(w, "missing tpl", http.StatusInternalServerError)

		return
	}

	_ = tmpl.Execute(w, newJob)
}

func (s *Server) getJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	tmpl, ok := s.tmpl["static/templates/job_rows.html"]
	if !ok {
		http.Error(w, "missing tpl", http.StatusInternalServerError)
		return
	}

	jobs, err := s.svc.All(context.Background())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	// Add SMS status to each job
	ctx := context.Background()
	for i := range jobs {
		smsStatus, _ := s.svc.GetJobSMSStatus(ctx, jobs[i].ID)
		jobs[i].SMSStatus = smsStatus
	}

	_ = tmpl.Execute(w, jobs)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	ctx := r.Context()

	id, ok := getIDFromRequest(r)
	if !ok {
		http.Error(w, "Invalid ID", http.StatusUnprocessableEntity)

		return
	}

	filePath, err := s.svc.GetCSV(ctx, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		http.Error(w, "Failed to open file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	fileName := filepath.Base(filePath)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", fileName))
	w.Header().Set("Content-Type", "text/csv")

	_, err = io.Copy(w, file)
	if err != nil {
		http.Error(w, "Failed to send file", http.StatusInternalServerError)
		return
	}
}

type csvViewResponse struct {
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
	Error   string     `json:"error,omitempty"`
}

// haversineDistance calculates the distance between two points on Earth in kilometers
// using the Haversine formula
func haversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0

	// Convert degrees to radians
	lat1Rad := lat1 * math.Pi / 180
	lon1Rad := lon1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	lon2Rad := lon2 * math.Pi / 180

	// Haversine formula
	dLat := lat2Rad - lat1Rad
	dLon := lon2Rad - lon1Rad

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(dLon/2)*math.Sin(dLon/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return earthRadiusKm * c
}

func (s *Server) viewCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, ok := getIDFromRequest(r)
	if !ok {
		apiError := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: "Invalid ID",
		}

		renderJSON(w, http.StatusUnprocessableEntity, apiError)

		return
	}

	// Get job to retrieve search coordinates
	job, err := s.svc.Get(ctx, id)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusNotFound,
			Message: "Job not found",
		}

		renderJSON(w, http.StatusNotFound, apiError)

		return
	}

	// Parse search coordinates
	var searchLat, searchLon float64
	if job.Data.Lat != "" && job.Data.Lon != "" {
		searchLat, err = strconv.ParseFloat(job.Data.Lat, 64)
		if err != nil {
			searchLat = 0
		}

		searchLon, err = strconv.ParseFloat(job.Data.Lon, 64)
		if err != nil {
			searchLon = 0
		}
	}

	filePath, err := s.svc.GetCSV(ctx, id)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusNotFound,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusNotFound, apiError)

		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: "Failed to open file",
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	allRows, err := reader.ReadAll()
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: fmt.Sprintf("Failed to parse CSV: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	if len(allRows) == 0 {
		apiError := apiError{
			Code:    http.StatusNotFound,
			Message: "CSV file is empty",
		}

		renderJSON(w, http.StatusNotFound, apiError)

		return
	}

	// Columns to keep: latitude, longitude, distance (calculated), phone, address, title, category
	desiredColumns := []string{"latitude", "longitude", "phone", "address", "title", "category"}

	// Find column indices
	headerRow := allRows[0]
	columnIndices := make(map[string]int)
	for i, col := range headerRow {
		colLower := strings.ToLower(strings.TrimSpace(col))
		columnIndices[colLower] = i
	}

	// Find which desired columns exist in the CSV
	foundHeaders := []string{}
	foundIndices := []int{}
	latIdx := -1
	lonIdx := -1

	for _, desiredCol := range desiredColumns {
		if idx, exists := columnIndices[strings.ToLower(desiredCol)]; exists {
			foundHeaders = append(foundHeaders, headerRow[idx])
			foundIndices = append(foundIndices, idx)

			// Track latitude and longitude indices for distance calculation
			if strings.ToLower(desiredCol) == "latitude" {
				latIdx = len(foundHeaders) - 1
			}
			if strings.ToLower(desiredCol) == "longitude" {
				lonIdx = len(foundHeaders) - 1
			}
		}
	}

	if len(foundHeaders) == 0 {
		apiError := apiError{
			Code:    http.StatusBadRequest,
			Message: "None of the requested columns found in CSV",
		}

		renderJSON(w, http.StatusBadRequest, apiError)

		return
	}

	// Insert distance column after longitude if we have search coordinates and lat/lon columns
	hasSearchCoords := searchLat != 0 || searchLon != 0
	hasLatLon := latIdx >= 0 && lonIdx >= 0

	if hasSearchCoords && hasLatLon {
		// Insert "distance (km)" header after longitude
		distanceHeader := "distance (km)"
		foundHeaders = append(foundHeaders[:lonIdx+1], append([]string{distanceHeader}, foundHeaders[lonIdx+1:]...)...)
	}

	// Find phone column index in original CSV for SMS lookup
	phoneOrigIdx := -1
	if idx, exists := columnIndices["phone"]; exists {
		phoneOrigIdx = idx
	}

	// Extract filtered rows and calculate distances, add SMS response data
	filteredRows := [][]string{}
	for i := 1; i < len(allRows); i++ {
		row := allRows[i]
		filteredRow := []string{}
		for _, idx := range foundIndices {
			if idx < len(row) {
				filteredRow = append(filteredRow, row[idx])
			} else {
				filteredRow = append(filteredRow, "")
			}
		}

		// Calculate and insert distance if we have the required data
		if hasSearchCoords && hasLatLon && latIdx >= 0 && lonIdx >= 0 {
			var distanceStr string
			if latIdx < len(filteredRow) && lonIdx < len(filteredRow) {
				resultLat, errLat := strconv.ParseFloat(strings.TrimSpace(filteredRow[latIdx]), 64)
				resultLon, errLon := strconv.ParseFloat(strings.TrimSpace(filteredRow[lonIdx]), 64)

				if errLat == nil && errLon == nil {
					distance := haversineDistance(searchLat, searchLon, resultLat, resultLon)
					distanceStr = fmt.Sprintf("%.2f", distance)
				} else {
					distanceStr = ""
				}
			} else {
				distanceStr = ""
			}

			// Insert distance after longitude
			filteredRow = append(filteredRow[:lonIdx+1], append([]string{distanceStr}, filteredRow[lonIdx+1:]...)...)
		}

		// Get SMS response for this phone number
		// Use original row index to avoid issues with distance column insertion
		var smsMsg, smsCost, smsMsgID, smsStatus string
		if phoneOrigIdx >= 0 && phoneOrigIdx < len(row) {
			phoneNumber := strings.TrimSpace(row[phoneOrigIdx])
			if phoneNumber != "" {
				// Clean phone number for lookup - keep leading 0 if present
				cleanPhone := phoneNumber
				cleanPhone = strings.TrimPrefix(cleanPhone, "+")
				cleanPhone = strings.ReplaceAll(cleanPhone, " ", "")
				cleanPhone = strings.ReplaceAll(cleanPhone, "-", "")
				cleanPhone = strings.ReplaceAll(cleanPhone, "(", "")
				cleanPhone = strings.ReplaceAll(cleanPhone, ")", "")
				
				// Remove "91" prefix if present, but keep leading 0
				if strings.HasPrefix(cleanPhone, "91") && len(cleanPhone) > 2 {
					cleanPhone = cleanPhone[2:]
					// Add leading 0 if it doesn't have one (Indian mobile format)
					if !strings.HasPrefix(cleanPhone, "0") && len(cleanPhone) == 10 {
						cleanPhone = "0" + cleanPhone
					}
				}

				// Get SMS response from repository using Service helper method
				smsResp, err := s.svc.GetSMSResponse(ctx, cleanPhone)
				if err == nil && smsResp != nil && smsResp.Msg != "" {
					smsMsg = smsResp.Msg
					if smsResp.Cost > 0 {
						smsCost = fmt.Sprintf("%.2f", smsResp.Cost)
					}
					smsMsgID = smsResp.MsgID
					smsStatus = smsResp.Status
					log.Printf("✅ Found SMS response for %s: MsgID=%s, Status=%s, Cost=%.2f", cleanPhone, smsMsgID, smsStatus, smsResp.Cost)
				} else if err != nil {
					log.Printf("❌ Error getting SMS response for %s: %v", cleanPhone, err)
				} else {
					log.Printf("⚠️  No SMS response found for %s (response is nil or empty)", cleanPhone)
				}
			}
		}

		// Add SMS response columns at the end
		filteredRow = append(filteredRow, smsMsg, smsCost, smsMsgID, smsStatus)

		filteredRows = append(filteredRows, filteredRow)
	}

	// Sort by distance if distance column exists
	if hasSearchCoords && hasLatLon && latIdx >= 0 && lonIdx >= 0 {
		distanceColIdx := lonIdx + 1
		sort.Slice(filteredRows, func(i, j int) bool {
			distI := filteredRows[i][distanceColIdx]
			distJ := filteredRows[j][distanceColIdx]

			// Parse distances
			valI, errI := strconv.ParseFloat(distI, 64)
			valJ, errJ := strconv.ParseFloat(distJ, 64)

			// If both are valid, compare them
			if errI == nil && errJ == nil {
				return valI < valJ
			}

			// If one is invalid, put it at the end
			if errI != nil && errJ == nil {
				return false
			}
			if errI == nil && errJ != nil {
				return true
			}

			// Both invalid, keep original order
			return false
		})
	}

	// Add SMS response columns to headers
	foundHeaders = append(foundHeaders, "SMS Message", "SMS Cost", "SMS MsgID", "SMS Status")

	// Add serial number column as the first column
	foundHeaders = append([]string{"S.No"}, foundHeaders...)
	for i := range filteredRows {
		serialNum := strconv.Itoa(i + 1)
		filteredRows[i] = append([]string{serialNum}, filteredRows[i]...)
	}

	response := csvViewResponse{
		Headers: foundHeaders,
		Rows:    filteredRows,
	}

	renderJSON(w, http.StatusOK, response)
}

func (s *Server) sendSMS(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, ok := getIDFromRequest(r)
	if !ok {
		apiError := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: "Invalid ID",
		}

		renderJSON(w, http.StatusUnprocessableEntity, apiError)

		return
	}

	// Get CSV file and extract phone numbers
	filePath, err := s.svc.GetCSV(ctx, id)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusNotFound,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusNotFound, apiError)

		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: "Failed to open file",
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	allRows, err := reader.ReadAll()
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: fmt.Sprintf("Failed to parse CSV: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	if len(allRows) == 0 {
		apiError := apiError{
			Code:    http.StatusNotFound,
			Message: "CSV file is empty",
		}

		renderJSON(w, http.StatusNotFound, apiError)

		return
	}

	// Find phone column index
	headerRow := allRows[0]
	phoneColIdx := -1
	for i, col := range headerRow {
		if strings.ToLower(strings.TrimSpace(col)) == "phone" {
			phoneColIdx = i
			break
		}
	}

	if phoneColIdx == -1 {
		apiError := apiError{
			Code:    http.StatusBadRequest,
			Message: "Phone column not found in CSV",
		}

		renderJSON(w, http.StatusBadRequest, apiError)

		return
	}

	// Extract phone numbers
	phoneNumbers := []string{}
	for i := 1; i < len(allRows); i++ {
		if phoneColIdx < len(allRows[i]) {
			phone := strings.TrimSpace(allRows[i][phoneColIdx])
			if phone != "" {
				phoneNumbers = append(phoneNumbers, phone)
			}
		}
	}

	if len(phoneNumbers) == 0 {
		apiError := apiError{
			Code:    http.StatusBadRequest,
			Message: "No phone numbers found in CSV",
		}

		renderJSON(w, http.StatusBadRequest, apiError)

		return
	}

	// Send SMS
	log.Printf("Job %s: Starting SMS sending for %d phone numbers", id, len(phoneNumbers))
	smsResponse, err := s.svc.smsService.SendSMS(ctx, phoneNumbers)
	if err != nil {
		log.Printf("Job %s: ❌ SMS sending failed: %v", id, err)
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: fmt.Sprintf("Failed to send SMS: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	log.Printf("Job %s: SMS sending completed - Sent: %d, Failed: %d", id, len(smsResponse.Sent), len(smsResponse.Failed))

	// Update job SMS status
	sentCount := len(smsResponse.Sent)
	failedCount := len(smsResponse.Failed)
	totalCount := len(phoneNumbers)
	_ = s.svc.UpdateJobSMSStatus(ctx, id, sentCount, failedCount, totalCount)

	renderJSON(w, http.StatusOK, smsResponse)
	
	// Refresh SMS credit balance after sending
	go func() {
		credit, err := GetSMSCredit(context.Background())
		if err == nil {
			log.Printf("SMS Credit Balance: %d (%s)", credit.Balance, credit.Type)
		}
	}()
}

func (s *Server) getSMSCredit(w http.ResponseWriter, r *http.Request) {
	credit, err := GetSMSCredit(r.Context())
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: fmt.Sprintf("Failed to get SMS credit: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	renderJSON(w, http.StatusOK, credit)
}

type testSMSRequest struct {
	PhoneNumber string `json:"phone_number"`
}

func (s *Server) testSMS(w http.ResponseWriter, r *http.Request) {
	var req testSMSRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusUnprocessableEntity, apiError)

		return
	}

	if req.PhoneNumber == "" {
		apiError := apiError{
			Code:    http.StatusBadRequest,
			Message: "phone_number is required",
		}

		renderJSON(w, http.StatusBadRequest, apiError)

		return
	}

	// Send SMS to the test number
	smsResponse, err := s.svc.smsService.SendSMS(r.Context(), []string{req.PhoneNumber})
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: fmt.Sprintf("Failed to send SMS: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	renderJSON(w, http.StatusOK, smsResponse)
}

func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		return
	}

	deleteID, ok := getIDFromRequest(r)
	if !ok {
		http.Error(w, "Invalid ID", http.StatusUnprocessableEntity)

		return
	}

	err := s.svc.Delete(r.Context(), deleteID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	w.WriteHeader(http.StatusOK)
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type apiScrapeRequest struct {
	Name string
	JobData
}

type apiScrapeResponse struct {
	ID string `json:"id"`
}

func (s *Server) redocHandler(w http.ResponseWriter, _ *http.Request) {
	tmpl, ok := s.tmpl["static/templates/redoc.html"]
	if !ok {
		http.Error(w, "missing tpl", http.StatusInternalServerError)

		return
	}

	_ = tmpl.Execute(w, nil)
}

func (s *Server) apiScrape(w http.ResponseWriter, r *http.Request) {
	var req apiScrapeRequest

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		ans := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusUnprocessableEntity, ans)

		return
	}

	newJob := Job{
		ID:     uuid.New().String(),
		Name:   req.Name,
		Date:   time.Now().UTC(),
		Status: StatusPending,
		Data:   req.JobData,
	}

	// convert to seconds
	newJob.Data.MaxTime *= time.Second

	err = newJob.Validate()
	if err != nil {
		ans := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusUnprocessableEntity, ans)

		return
	}

	err = s.svc.Create(r.Context(), &newJob)
	if err != nil {
		ans := apiError{
			Code:    http.StatusInternalServerError,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusInternalServerError, ans)

		return
	}

	ans := apiScrapeResponse{
		ID: newJob.ID,
	}

	renderJSON(w, http.StatusCreated, ans)
}

func (s *Server) apiGetJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.svc.All(r.Context())
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	renderJSON(w, http.StatusOK, jobs)
}

func (s *Server) apiGetJob(w http.ResponseWriter, r *http.Request) {
	id, ok := getIDFromRequest(r)
	if !ok {
		apiError := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: "Invalid ID",
		}

		renderJSON(w, http.StatusUnprocessableEntity, apiError)

		return
	}

	job, err := s.svc.Get(r.Context(), id)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusNotFound,
			Message: http.StatusText(http.StatusNotFound),
		}

		renderJSON(w, http.StatusNotFound, apiError)

		return
	}

	renderJSON(w, http.StatusOK, job)
}

func (s *Server) apiDeleteJob(w http.ResponseWriter, r *http.Request) {
	id, ok := getIDFromRequest(r)
	if !ok {
		apiError := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: "Invalid ID",
		}

		renderJSON(w, http.StatusUnprocessableEntity, apiError)

		return
	}

	err := s.svc.Delete(r.Context(), id)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusInternalServerError,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusInternalServerError, apiError)

		return
	}

	w.WriteHeader(http.StatusOK)
}

type geocodeRequest struct {
	Place string `json:"place"`
}

type geocodeResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Error     string  `json:"error,omitempty"`
}

func (s *Server) geocode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		apiError := apiError{
			Code:    http.StatusMethodNotAllowed,
			Message: "Method not allowed",
		}

		renderJSON(w, http.StatusMethodNotAllowed, apiError)

		return
	}

	var req geocodeRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		apiError := apiError{
			Code:    http.StatusUnprocessableEntity,
			Message: err.Error(),
		}

		renderJSON(w, http.StatusUnprocessableEntity, apiError)

		return
	}

	if req.Place == "" {
		apiError := apiError{
			Code:    http.StatusBadRequest,
			Message: "place parameter is required",
		}

		renderJSON(w, http.StatusBadRequest, apiError)

		return
	}

	// Use Nominatim (OpenStreetMap) for geocoding - free and no API key required
	// URL encode the place name properly
	encodedPlace := url.QueryEscape(req.Place)
	geocodeURL := fmt.Sprintf("https://nominatim.openstreetmap.org/search?q=%s&format=json&limit=1", encodedPlace)

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	reqHTTP, err := http.NewRequest(http.MethodGet, geocodeURL, nil)
	if err != nil {
		geocodeResp := geocodeResponse{
			Error: fmt.Sprintf("Failed to create request: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, geocodeResp)

		return
	}

	// Nominatim requires a User-Agent header
	reqHTTP.Header.Set("User-Agent", "Google-Maps-Scraper/1.0")

	resp, err := client.Do(reqHTTP)
	if err != nil {
		geocodeResp := geocodeResponse{
			Error: fmt.Sprintf("Failed to geocode: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, geocodeResp)

		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		geocodeResp := geocodeResponse{
			Error: fmt.Sprintf("Geocoding service returned status: %d", resp.StatusCode),
		}

		renderJSON(w, http.StatusInternalServerError, geocodeResp)

		return
	}

	var results []struct {
		Lat string `json:"lat"`
		Lon string `json:"lon"`
	}

	err = json.NewDecoder(resp.Body).Decode(&results)
	if err != nil {
		geocodeResp := geocodeResponse{
			Error: fmt.Sprintf("Failed to parse response: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, geocodeResp)

		return
	}

	if len(results) == 0 {
		geocodeResp := geocodeResponse{
			Error: "No results found for the given place",
		}

		renderJSON(w, http.StatusNotFound, geocodeResp)

		return
	}

	lat, err := strconv.ParseFloat(results[0].Lat, 64)
	if err != nil {
		geocodeResp := geocodeResponse{
			Error: fmt.Sprintf("Failed to parse latitude: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, geocodeResp)

		return
	}

	lon, err := strconv.ParseFloat(results[0].Lon, 64)
	if err != nil {
		geocodeResp := geocodeResponse{
			Error: fmt.Sprintf("Failed to parse longitude: %v", err),
		}

		renderJSON(w, http.StatusInternalServerError, geocodeResp)

		return
	}

	geocodeResp := geocodeResponse{
		Latitude:  lat,
		Longitude: lon,
	}

	renderJSON(w, http.StatusOK, geocodeResp)
}

func renderJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	_ = json.NewEncoder(w).Encode(data)
}

func formatDate(t time.Time) string {
	return t.Format("Jan 02, 2006 15:04:05")
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self' cdn.redoc.ly cdnjs.cloudflare.com 'unsafe-inline' 'unsafe-eval'; "+
				"worker-src 'self' blob:; "+
				"style-src 'self' 'unsafe-inline' fonts.googleapis.com; "+
				"img-src 'self' data: cdn.redoc.ly; "+
				"font-src 'self' fonts.gstatic.com; "+
				"connect-src 'self' nominatim.openstreetmap.org")

		next.ServeHTTP(w, r)
	})
}
