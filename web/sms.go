package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	smsAPIHost     = "sms.bulksmsind.in"
	smsUsername    = "scrapmate"
	smsSenderName  = "SCRPMT"
	smsType        = "TRANS"
	smsAPIKey      = "1bf0131f-d1f2-49ed-9c57-19f1b4400f32"
	smsPEID        = "1701173389563945545"
	smsTemplateID  = "1707176897029207625"
	smsMessage     = "Scrapmate offers doorstep scrap and food waste pickup , high scrap prices on iOS and Android https://play.google.com/store/apps/details?id=com.alpts.scrapmate"
)

type SMSService struct {
	repo SMSRepository
}

func NewSMSService(repo SMSRepository) *SMSService {
	return &SMSService{
		repo: repo,
	}
}

type SMSResponse struct {
	Success bool     `json:"success"`
	Message string   `json:"message"`
	Sent    []string `json:"sent,omitempty"`
	Failed  []string `json:"failed,omitempty"`
}

func (s *SMSService) SendSMS(ctx context.Context, phoneNumbers []string) (*SMSResponse, error) {
	if len(phoneNumbers) == 0 {
		return nil, fmt.Errorf("no phone numbers provided")
	}

	// Clean phone numbers (remove spaces, +, -, parentheses, etc.)
	// Also remove "91" prefix for Indian numbers to ensure consistency
	cleanedNumbers := make([]string, 0, len(phoneNumbers))
	for _, phone := range phoneNumbers {
		cleaned := strings.TrimSpace(phone)
		cleaned = strings.TrimPrefix(cleaned, "+")
		cleaned = strings.ReplaceAll(cleaned, " ", "")
		cleaned = strings.ReplaceAll(cleaned, "-", "")
		cleaned = strings.ReplaceAll(cleaned, "(", "")
		cleaned = strings.ReplaceAll(cleaned, ")", "")
		// Remove "91" prefix for Indian numbers (consistent with viewCSV)
		if strings.HasPrefix(cleaned, "91") && len(cleaned) > 2 {
			cleaned = cleaned[2:]
		}
		if cleaned != "" {
			cleanedNumbers = append(cleanedNumbers, cleaned)
		}
	}

	if len(cleanedNumbers) == 0 {
		return nil, fmt.Errorf("no valid phone numbers found")
	}

	// Check which numbers have already been sent
	alreadySent := make(map[string]bool)
	for _, phone := range cleanedNumbers {
		sent, _ := s.repo.IsSent(ctx, phone)
		alreadySent[phone] = sent
	}

	// Filter out already sent numbers
	toSend := make([]string, 0)
	for _, phone := range cleanedNumbers {
		if !alreadySent[phone] {
			toSend = append(toSend, phone)
		}
	}

	if len(toSend) == 0 {
		// All numbers already sent - return them in the Sent array for status tracking
		return &SMSResponse{
			Success: true,
			Message: "All phone numbers have already been sent SMS",
			Sent:    cleanedNumbers, // Return all cleaned numbers as "sent" for status tracking
			Failed:  []string{},
		}, nil
	}

	// Send SMS to each number
	sent := make([]string, 0)
	failed := make([]string, 0)
	total := len(toSend)

	log.Printf("Starting SMS sending: %d numbers to send", total)

	for i, phone := range toSend {
		log.Printf("[%d/%d] Sending SMS to %s...", i+1, total, phone)
		
		smsResponse, err := s.sendSingleSMS(ctx, phone)
		if err != nil {
			log.Printf("[%d/%d] ❌ FAILED to send SMS to %s: %v", i+1, total, phone, err)
			failed = append(failed, phone)
			continue
		}

		// Mark as sent in repository with SMS response data
		err = s.repo.MarkSent(ctx, phone, smsResponse)
		if err != nil {
			log.Printf("[%d/%d] ⚠️  Failed to mark phone %s as sent: %v", i+1, total, phone, err)
		} else {
			log.Printf("[%d/%d] ✅ SUCCESS: %s - MsgID: %s, Cost: %.2f, Status: %s", 
				i+1, total, phone, smsResponse.MsgID, smsResponse.Cost, smsResponse.Status)
		}

		sent = append(sent, phone)
		// Small delay to avoid rate limiting
		time.Sleep(100 * time.Millisecond)
	}

	log.Printf("SMS sending completed: %d sent, %d failed out of %d total", len(sent), len(failed), total)

	response := &SMSResponse{
		Success: len(failed) == 0,
		Message: fmt.Sprintf("Sent to %d numbers, %d failed", len(sent), len(failed)),
		Sent:    sent,
		Failed:  failed,
	}

	return response, nil
}

func (s *SMSService) sendSingleSMS(ctx context.Context, phoneNumber string) (*SMSResponseData, error) {
	params := url.Values{}
	params.Set("username", smsUsername)
	params.Set("message", smsMessage)
	params.Set("sendername", smsSenderName)
	params.Set("smstype", smsType)
	params.Set("numbers", phoneNumber)
	params.Set("apikey", smsAPIKey)
	params.Set("peid", smsPEID)
	params.Set("templateid", smsTemplateID)

	reqURL := fmt.Sprintf("https://%s/v2/sendSMS?%s", smsAPIHost, params.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send SMS: %w", err)
	}
	defer resp.Body.Close()

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Log the response for debugging
	log.Printf("SMS API Response for %s: HTTP Status=%d, Response Body=%s", phoneNumber, resp.StatusCode, string(body))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("SMS API returned status %d: %s", resp.StatusCode, string(body))
	}

	// Check if response indicates success
	// API returns an array: [{"msg":"successfully submitted","cost":1,"msgid":"...","status":"success"}]
	var apiRespArray []map[string]interface{}
	var smsResponse *SMSResponseData
	
	if err := json.Unmarshal(body, &apiRespArray); err == nil && len(apiRespArray) > 0 {
		apiResp := apiRespArray[0]
		
		// Extract response data
		smsResponse = &SMSResponseData{}
		if msg, ok := apiResp["msg"].(string); ok {
			smsResponse.Msg = msg
		}
		if cost, ok := apiResp["cost"].(float64); ok {
			smsResponse.Cost = cost
		} else if cost, ok := apiResp["cost"].(int); ok {
			smsResponse.Cost = float64(cost)
		}
		if msgid, ok := apiResp["msgid"].(string); ok {
			smsResponse.MsgID = msgid
		}
		if status, ok := apiResp["status"].(string); ok {
			smsResponse.Status = status
			if status != "success" && status != "Success" && status != "SUCCESS" {
				return nil, fmt.Errorf("SMS API returned error status '%s': %v", status, apiResp)
			}
		}
		
		// Check for error field
		if errMsg, ok := apiResp["error"].(string); ok && errMsg != "" {
			return nil, fmt.Errorf("SMS API error: %s", errMsg)
		}
		// Check for msg field that might indicate error
		if msg, ok := apiResp["msg"].(string); ok {
			if strings.Contains(strings.ToLower(msg), "error") || strings.Contains(strings.ToLower(msg), "fail") {
				return nil, fmt.Errorf("SMS API error message: %s", msg)
			}
		}
	} else {
		// Try parsing as single object (fallback)
		var apiResp map[string]interface{}
		if err := json.Unmarshal(body, &apiResp); err == nil {
			smsResponse = &SMSResponseData{}
			if msg, ok := apiResp["msg"].(string); ok {
				smsResponse.Msg = msg
			}
			if cost, ok := apiResp["cost"].(float64); ok {
				smsResponse.Cost = cost
			}
			if msgid, ok := apiResp["msgid"].(string); ok {
				smsResponse.MsgID = msgid
			}
			if status, ok := apiResp["status"].(string); ok {
				smsResponse.Status = status
				if status != "success" && status != "Success" && status != "SUCCESS" {
					return nil, fmt.Errorf("SMS API returned error status '%s': %v", status, apiResp)
				}
			}
		}
	}

	if smsResponse == nil {
		return nil, fmt.Errorf("failed to parse SMS API response")
	}

	return smsResponse, nil
}

type SMSResponseData struct {
	Msg    string
	Cost   float64
	MsgID  string
	Status string
}

type SMSCreditResponse struct {
	Balance int    `json:"balance"`
	Type    string `json:"type"`
}

type SMSRepository interface {
	IsSent(ctx context.Context, phoneNumber string) (bool, error)
	MarkSent(ctx context.Context, phoneNumber string, response *SMSResponseData) error
	GetSMSResponse(ctx context.Context, phoneNumber string) (*SMSResponseData, error)
	GetAllSent(ctx context.Context) (map[string]bool, error)
	GetJobSMSStatus(ctx context.Context, jobID string) (*JobSMSStatus, error)
	UpdateJobSMSStatus(ctx context.Context, jobID string, sentCount, failedCount, totalCount int) error
}

func GetSMSCredit(ctx context.Context) (*SMSCreditResponse, error) {
	reqURL := fmt.Sprintf("https://%s/getSMSCredit?username=%s&apikey=%s", smsAPIHost, smsUsername, smsAPIKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get SMS credit: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// API returns format: [[86262,"TRANS"]]
	var apiResp [][]interface{}
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(apiResp) == 0 || len(apiResp[0]) < 2 {
		return nil, fmt.Errorf("invalid response format")
	}

	credit := &SMSCreditResponse{}
	
	// Parse balance (first element)
	if balance, ok := apiResp[0][0].(float64); ok {
		credit.Balance = int(balance)
	} else if balance, ok := apiResp[0][0].(int); ok {
		credit.Balance = balance
	} else {
		return nil, fmt.Errorf("invalid balance format")
	}

	// Parse type (second element)
	if smsType, ok := apiResp[0][1].(string); ok {
		credit.Type = smsType
	} else {
		credit.Type = "TRANS"
	}

	return credit, nil
}
