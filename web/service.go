package web

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Service struct {
	repo       JobRepository
	smsRepo    SMSRepository
	smsService *SMSService
	dataFolder string
}

func NewService(repo JobRepository, smsRepo SMSRepository, dataFolder string) *Service {
	smsService := NewSMSService(smsRepo)
	return &Service{
		repo:       repo,
		smsRepo:    smsRepo,
		smsService: smsService,
		dataFolder: dataFolder,
	}
}

func (s *Service) Create(ctx context.Context, job *Job) error {
	return s.repo.Create(ctx, job)
}

func (s *Service) All(ctx context.Context) ([]Job, error) {
	return s.repo.Select(ctx, SelectParams{})
}

func (s *Service) Get(ctx context.Context, id string) (Job, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	if strings.Contains(id, "/") || strings.Contains(id, "\\") || strings.Contains(id, "..") {
		return fmt.Errorf("invalid file name")
	}

	datapath := filepath.Join(s.dataFolder, id+".csv")

	if _, err := os.Stat(datapath); err == nil {
		if err := os.Remove(datapath); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) Update(ctx context.Context, job *Job) error {
	return s.repo.Update(ctx, job)
}

func (s *Service) SelectPending(ctx context.Context) ([]Job, error) {
	return s.repo.Select(ctx, SelectParams{Status: StatusPending, Limit: 1})
}

func (s *Service) GetCSV(_ context.Context, id string) (string, error) {
	if strings.Contains(id, "/") || strings.Contains(id, "\\") || strings.Contains(id, "..") {
		return "", fmt.Errorf("invalid file name")
	}

	datapath := filepath.Join(s.dataFolder, id+".csv")

	if _, err := os.Stat(datapath); os.IsNotExist(err) {
		return "", fmt.Errorf("csv file not found for job %s", id)
	}

	return datapath, nil
}

func (s *Service) GetJobSMSStatus(ctx context.Context, jobID string) (*JobSMSStatus, error) {
	if smsRepo, ok := s.smsRepo.(interface {
		GetJobSMSStatus(context.Context, string) (*JobSMSStatus, error)
	}); ok {
		return smsRepo.GetJobSMSStatus(ctx, jobID)
	}
	return nil, fmt.Errorf("SMS repository does not support job status")
}

func (s *Service) UpdateJobSMSStatus(ctx context.Context, jobID string, sentCount, failedCount, totalCount int) error {
	if smsRepo, ok := s.smsRepo.(interface {
		UpdateJobSMSStatus(context.Context, string, int, int, int) error
	}); ok {
		return smsRepo.UpdateJobSMSStatus(ctx, jobID, sentCount, failedCount, totalCount)
	}
	return nil
}

// GetSMSResponse is a helper method to get SMS response data
func (s *Service) GetSMSResponse(ctx context.Context, phoneNumber string) (*SMSResponseData, error) {
	if smsRepo, ok := s.smsRepo.(interface {
		GetSMSResponse(context.Context, string) (*SMSResponseData, error)
	}); ok {
		return smsRepo.GetSMSResponse(ctx, phoneNumber)
	}
	return nil, fmt.Errorf("SMS repository does not support GetSMSResponse")
}
