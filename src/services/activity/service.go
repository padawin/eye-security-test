package activity

// mockable db_activity_service.go

import (
	"context"
	"errors"
	"eyesecurity/internal/berror"
	"eyesecurity/src/entities"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	maxFileNameLength = 255
	maxFieldLength    = 1024
)

var (
	ErrSaveActivityFile   = errors.New("save activity file")
	ErrInput              = errors.New("provided file")
	ErrInvalidFileName    = errors.New("the file name must not be empty")
	ErrMissingFileContent = errors.New("the provided file is empty")
	ErrInvalidRows        = errors.New("some rows are invalid")
	ErrFileNameTooLong    = errors.New("the file name is too long")
)

type ActivityServiceModel interface {
	InsertActivity(ctx context.Context, importId uuid.UUID, filename string, rows []entities.ActivityRow) ([]string, error)
}

type Service struct {
	db ActivityServiceModel
}

func NewService(db ActivityServiceModel) *Service {
	return &Service{
		db: db,
	}
}

// SaveActivityFile validates and stores the provided file content in database.
// It returns:
// - an ID (uuid) associated with the saved import,
// - a list of validation errors if the rows are invalid,
// - a general error if some issue occurs
//
// If the error is a ErrInput, the cause is from the provided input, otherwise it can come from a server error, or
// anything non user-related.
func (s *Service) SaveActivityFile(ctx context.Context, fileName string, content [][]string) (*uuid.UUID, []string, error) {
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		return nil, nil, berror.New(ErrSaveActivityFile, ErrInput, ErrInvalidFileName)
	}
	if len(fileName) > maxFileNameLength {
		return nil, nil, berror.New(ErrSaveActivityFile, ErrInput, ErrFileNameTooLong)
	}

	if len(content) == 0 {
		return nil, nil, berror.New(ErrSaveActivityFile, ErrInput, ErrMissingFileContent)
	}

	importId, err := uuid.NewUUID()
	if err != nil {
		return nil, nil, berror.New(ErrSaveActivityFile, err)
	}

	rows, errs := s.createRows(content)
	if len(errs) > 0 {
		return nil, errs, berror.New(ErrSaveActivityFile, ErrInput, ErrInvalidRows)
	}

	duplicated, err := s.db.InsertActivity(ctx, importId, fileName, rows)
	if err != nil {
		return nil, nil, berror.New(ErrSaveActivityFile, err)
	}

	errs = make([]string, 0, len(duplicated))
	if len(duplicated) > 0 {
		for _, dup := range duplicated {
			errs = append(errs, fmt.Sprintf("ID %s has already been imported", dup))
		}
	}

	return &importId, errs, nil
}

// createRows is responsible to convert the slice of slices of strings to a slice of structs while validating the
// provided data.
// It returns the data and a slice of errors if the data are invalid.
func (s *Service) createRows(content [][]string) ([]entities.ActivityRow, []string) {
	rows := make([]entities.ActivityRow, 0, len(content))
	errRows := []string{}
	for i, line := range content {
		if i == 0 {
			continue // Header
		}
		if len(line) != 6 {
			errRows = append(errRows, fmt.Sprintf("Line %d: exactly 6 columns are expected", i))
			continue
		}

		rowInvalid := false

		id, err := strconv.Atoi(strings.TrimSpace(line[0]))
		if err != nil {
			errRows = append(errRows, fmt.Sprintf("Line %d: %q is not an integer", i, line[0]))
			rowInvalid = true
		}

		assetName := strings.TrimSpace(line[1])
		if assetName == "" {
			errRows = append(errRows, fmt.Sprintf("Line %d: asset_name must not be empty", i))
			rowInvalid = true
		} else if len(assetName) > maxFieldLength {
			errRows = append(errRows, fmt.Sprintf("Line %d: asset_name is too long", i))
			rowInvalid = true
		}

		ip, err := netip.ParseAddr(strings.TrimSpace(line[2]))
		if err != nil {
			errRows = append(errRows, fmt.Sprintf("Line %d: %q is not a valid IP address", i, line[2]))
			rowInvalid = true
		}

		createdAt, err := time.Parse("02/01/2006 15:04", strings.TrimSpace(line[3]))
		if err != nil {
			errRows = append(errRows, fmt.Sprintf(`Line %d: %q is not a valid date time. Expected format is "02/01/2006 15:04"`, i, line[3]))
			rowInvalid = true
		}

		source := strings.TrimSpace(line[4])
		if source == "" {
			errRows = append(errRows, fmt.Sprintf("Line %d: source must not be empty", i))
			rowInvalid = true
		} else if len(source) > maxFieldLength {
			errRows = append(errRows, fmt.Sprintf("Line %d: source is too long", i))
			rowInvalid = true
		}

		category := strings.TrimSpace(line[5])
		if category == "" {
			errRows = append(errRows, fmt.Sprintf("Line %d: category must not be empty", i))
			rowInvalid = true
		} else if len(category) > maxFieldLength {
			errRows = append(errRows, fmt.Sprintf("Line %d: category is too long", i))
			rowInvalid = true
		}

		if rowInvalid {
			continue
		}

		rows = append(rows, entities.ActivityRow{
			ID:         id,
			AssetName:  assetName,
			IP:         ip.String(),
			CreatedUTC: createdAt,
			Source:     source,
			Category:   category,
		})
	}
	return rows, errRows
}
