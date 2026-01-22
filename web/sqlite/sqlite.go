package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	_ "modernc.org/sqlite" // sqlite driver

	"github.com/gosom/google-maps-scraper/web"
)

type repo struct {
	db *sql.DB
}

func New(path string) (web.JobRepository, error) {
	db, err := initDatabase(path)
	if err != nil {
		return nil, err
	}

	return &repo{db: db}, nil
}

func NewSMSRepository(path string) (web.SMSRepository, error) {
	db, err := initDatabase(path)
	if err != nil {
		return nil, err
	}

	return &repo{db: db}, nil
}

func (repo *repo) Get(ctx context.Context, id string) (web.Job, error) {
	const q = `SELECT * from jobs WHERE id = ?`

	row := repo.db.QueryRowContext(ctx, q, id)

	return rowToJob(row)
}

func (repo *repo) Create(ctx context.Context, job *web.Job) error {
	item, err := jobToRow(job)
	if err != nil {
		return err
	}

	const q = `INSERT INTO jobs (id, name, status, data, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`

	_, err = repo.db.ExecContext(ctx, q, item.ID, item.Name, item.Status, item.Data, item.CreatedAt, item.UpdatedAt)
	if err != nil {
		return err
	}

	return nil
}

func (repo *repo) Delete(ctx context.Context, id string) error {
	const q = `DELETE FROM jobs WHERE id = ?`

	_, err := repo.db.ExecContext(ctx, q, id)

	return err
}

func (repo *repo) Select(ctx context.Context, params web.SelectParams) ([]web.Job, error) {
	q := `SELECT * from jobs`

	var args []any

	if params.Status != "" {
		q += ` WHERE status = ?`

		args = append(args, params.Status)
	}

	q += " ORDER BY created_at DESC"

	if params.Limit > 0 {
		q += " LIMIT ?"

		args = append(args, params.Limit)
	}

	rows, err := repo.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var ans []web.Job

	for rows.Next() {
		job, err := rowToJob(rows)
		if err != nil {
			return nil, err
		}

		ans = append(ans, job)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return ans, nil
}

func (repo *repo) Update(ctx context.Context, job *web.Job) error {
	item, err := jobToRow(job)
	if err != nil {
		return err
	}

	const q = `UPDATE jobs SET name = ?, status = ?, data = ?, updated_at = ? WHERE id = ?`

	_, err = repo.db.ExecContext(ctx, q, item.Name, item.Status, item.Data, item.UpdatedAt, item.ID)

	return err
}

type scannable interface {
	Scan(dest ...any) error
}

func rowToJob(row scannable) (web.Job, error) {
	var j job

	err := row.Scan(&j.ID, &j.Name, &j.Status, &j.Data, &j.CreatedAt, &j.UpdatedAt)
	if err != nil {
		return web.Job{}, err
	}

	ans := web.Job{
		ID:     j.ID,
		Name:   j.Name,
		Status: j.Status,
		Date:   time.Unix(j.CreatedAt, 0).UTC(),
	}

	err = json.Unmarshal([]byte(j.Data), &ans.Data)
	if err != nil {
		return web.Job{}, err
	}

	return ans, nil
}

func jobToRow(item *web.Job) (job, error) {
	data, err := json.Marshal(item.Data)
	if err != nil {
		return job{}, err
	}

	return job{
		ID:        item.ID,
		Name:      item.Name,
		Status:    item.Status,
		Data:      string(data),
		CreatedAt: item.Date.Unix(),
		UpdatedAt: time.Now().UTC().Unix(),
	}, nil
}

type job struct {
	ID        string
	Name      string
	Status    string
	Data      string
	CreatedAt int64
	UpdatedAt int64
}

func initDatabase(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(30 * time.Minute)

	_, err = db.Exec("PRAGMA busy_timeout = 5000")
	if err != nil {
		return nil, err
	}

	_, err = db.Exec("PRAGMA journal_mode=WAL")
	if err != nil {
		return nil, err
	}

	_, err = db.Exec("PRAGMA synchronous=NORMAL")
	if err != nil {
		return nil, err
	}

	_, err = db.Exec("PRAGMA cache_size=1000")
	if err != nil {
		return nil, err
	}

	err = db.Ping()
	if err != nil {
		return nil, err
	}

	return db, createSchema(db)
}

func createSchema(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS jobs (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			status TEXT NOT NULL,
			data TEXT NOT NULL,
			created_at INT NOT NULL,
			updated_at INT NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS sms_sent (
			phone_number TEXT PRIMARY KEY,
			sent_at INT NOT NULL,
			sms_msg TEXT,
			sms_cost REAL,
			sms_msgid TEXT,
			sms_status TEXT,
			sms_response TEXT
		)
	`)
	if err != nil {
		return err
	}

	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS job_sms_status (
			job_id TEXT PRIMARY KEY,
			sent_count INT NOT NULL,
			failed_count INT NOT NULL,
			total_count INT NOT NULL,
			last_sent_at INT,
			FOREIGN KEY (job_id) REFERENCES jobs(id)
		)
	`)

	return err
}

// SMS Repository methods
func (repo *repo) IsSent(ctx context.Context, phoneNumber string) (bool, error) {
	const q = `SELECT COUNT(*) FROM sms_sent WHERE phone_number = ?`

	var count int
	err := repo.db.QueryRowContext(ctx, q, phoneNumber).Scan(&count)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

func (repo *repo) MarkSent(ctx context.Context, phoneNumber string, response *web.SMSResponseData) error {
	const q = `INSERT OR REPLACE INTO sms_sent (phone_number, sent_at, sms_msg, sms_cost, sms_msgid, sms_status, sms_response) VALUES (?, ?, ?, ?, ?, ?, ?)`

	var smsMsg, smsMsgID, smsStatus, smsResponseJSON string
	var smsCost float64
	
	if response != nil {
		smsMsg = response.Msg
		smsCost = response.Cost
		smsMsgID = response.MsgID
		smsStatus = response.Status
		
		// Store full response as JSON
		responseJSON, err := json.Marshal(response)
		if err == nil {
			smsResponseJSON = string(responseJSON)
		}
	}

	_, err := repo.db.ExecContext(ctx, q, phoneNumber, time.Now().UTC().Unix(), smsMsg, smsCost, smsMsgID, smsStatus, smsResponseJSON)

	return err
}

func (repo *repo) GetSMSResponse(ctx context.Context, phoneNumber string) (*web.SMSResponseData, error) {
	// Try multiple formats to match database records
	var response web.SMSResponseData
	var cost sql.NullFloat64
	var msg, msgid, status sql.NullString

	const q = `SELECT sms_msg, sms_cost, sms_msgid, sms_status FROM sms_sent WHERE phone_number = ?`
	
	// Try formats in order: exact, with leading 0, without leading 0, with 91 prefix
	formats := []string{phoneNumber}
	if strings.HasPrefix(phoneNumber, "0") {
		formats = append(formats, phoneNumber[1:]) // without leading 0
	} else {
		formats = append(formats, "0"+phoneNumber) // with leading 0
	}
	formats = append(formats, "91"+strings.TrimPrefix(phoneNumber, "0")) // with 91 prefix
	
	var err error
	for _, phoneFormat := range formats {
		err = repo.db.QueryRowContext(ctx, q, phoneFormat).Scan(&msg, &cost, &msgid, &status)
		if err == nil {
			// Found a match
			break
		}
		if err != sql.ErrNoRows {
			// Real error, return it
			return nil, err
		}
	}

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	if msg.Valid {
		response.Msg = msg.String
	}
	if cost.Valid {
		response.Cost = cost.Float64
	}
	if msgid.Valid {
		response.MsgID = msgid.String
	}
	if status.Valid {
		response.Status = status.String
	}

	return &response, nil
}

func (repo *repo) GetAllSent(ctx context.Context) (map[string]bool, error) {
	const q = `SELECT phone_number FROM sms_sent`

	rows, err := repo.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]bool)
	for rows.Next() {
		var phone string
		if err := rows.Scan(&phone); err != nil {
			continue
		}
		result[phone] = true
	}

	return result, rows.Err()
}

func (repo *repo) GetJobSMSStatus(ctx context.Context, jobID string) (*web.JobSMSStatus, error) {
	const q = `SELECT sent_count, failed_count, total_count, last_sent_at FROM job_sms_status WHERE job_id = ?`

	var status web.JobSMSStatus
	var lastSentAt sql.NullInt64

	err := repo.db.QueryRowContext(ctx, q, jobID).Scan(&status.SentCount, &status.FailedCount, &status.TotalCount, &lastSentAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return &web.JobSMSStatus{}, nil
		}
		return nil, err
	}

	if lastSentAt.Valid {
		t := time.Unix(lastSentAt.Int64, 0).UTC()
		status.LastSentAt = &t
	}

	return &status, nil
}

func (repo *repo) UpdateJobSMSStatus(ctx context.Context, jobID string, sentCount, failedCount, totalCount int) error {
	const q = `INSERT OR REPLACE INTO job_sms_status (job_id, sent_count, failed_count, total_count, last_sent_at) VALUES (?, ?, ?, ?, ?)`

	_, err := repo.db.ExecContext(ctx, q, jobID, sentCount, failedCount, totalCount, time.Now().UTC().Unix())

	return err
}
