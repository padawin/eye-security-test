package activity_test

import (
	"context"
	"eyesecurity/internal/berror"
	"eyesecurity/src/entities"
	"eyesecurity/src/services/activity"
	"eyesecurity/test/mocks"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

type SaveActivityTestSuite struct {
	suite.Suite

	ctrl *gomock.Controller
	db   *mocks.MockActivityServiceModel
}

func TestSaveActivityTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(SaveActivityTestSuite))
}

func (s *SaveActivityTestSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.db = mocks.NewMockActivityServiceModel(s.ctrl)
}

func (s *SaveActivityTestSuite) TestWithAnEmptyFileNameReturnsAnError() {
	service := activity.NewService(s.db)
	ctx := context.Background()
	_, _, err := service.SaveActivityFile(ctx, "", nil)
	s.Require().Error(err)
	s.True(berror.Is(err, activity.ErrSaveActivityFile))
	s.True(berror.Is(err, activity.ErrInput))
	s.True(berror.Is(err, activity.ErrInvalidFileName))
}

func (s *SaveActivityTestSuite) TestWithAnEmptyFileReturnsAnError() {
	service := activity.NewService(s.db)
	ctx := context.Background()
	_, _, err := service.SaveActivityFile(ctx, "some/file", nil)
	s.Require().Error(err)
	s.True(berror.Is(err, activity.ErrSaveActivityFile))
	s.True(berror.Is(err, activity.ErrInput))
	s.True(berror.Is(err, activity.ErrMissingFileContent))
}

func (s *SaveActivityTestSuite) TestWithInvalidRowsReturnsAnError() {
	service := activity.NewService(s.db)
	ctx := context.Background()
	rows := [][]string{
		{"id", "asset_name", "ip", "created_utc", "source", "category"}, // Header is ignored
		{"", ""},                         // not enough columns
		{"", "", "", "", "", "", "", ""}, // too many columns
		{"Not an int", "This is arbitrary", "257.365.21.55", "2026-12-04", "crowdstrike", "phishing"}, // Invalid data
	}
	_, rowErrors, err := service.SaveActivityFile(ctx, "some/file", rows)
	s.Require().Error(err)
	s.True(berror.Is(err, activity.ErrSaveActivityFile))
	s.True(berror.Is(err, activity.ErrInput))
	s.True(berror.Is(err, activity.ErrInvalidRows))
	s.Require().Len(rowErrors, 5)
	s.Equal("Line 1: exactly 6 columns are expected", rowErrors[0])
	s.Equal("Line 2: exactly 6 columns are expected", rowErrors[1])
	s.Equal(`Line 3: "Not an int" is not an integer`, rowErrors[2])
	s.Equal(`Line 3: "257.365.21.55" is not a valid IP address`, rowErrors[3])
	s.Equal(`Line 3: "2026-12-04" is not a valid date time. Expected format is "02/01/2006 15:04"`, rowErrors[4])
}

func (s *SaveActivityTestSuite) TestReturnsANewImportID() {
	service := activity.NewService(s.db)
	ctx := context.Background()
	rows := [][]string{
		{"id", "asset_name", "ip", "created_utc", "source", "category"},
		{"119611", "server_horizon", "102.145.229.227", "27/02/2024 00:00", "pxtrpf", "explaoit-public facing"},
		{"142280", "address_artichoke", "118.123.166.144", "06/09/2024 00:00", "defender", "valida_accounts"},
		{"315061", "server_spray", "18.147.227.44", "08/04/2024 00:00", "crowdstrike", "supply chain compromise"},
		{"402618", "server_spark", "8.245.154.104", "04/02/2024 00:00", "pxtrpf", "phising"},
		{"657001", "server_serenade", "99.111.27.245", "17/08/2024 00:00", "pxtrpf", "phising"},
		{"281682", "name_flare", "15.232.2.167", "12/06/2024 00:00", "crowdstrike_cs", "Replication through removable media"},
		{"856468", "script_shrine", "98.157.98.17", "03/06/2024 00:00", "crowdstrike", "phising"},
	}
	date1, _ := time.Parse("02/01/2006 15:04", "27/02/2024 00:00")
	date2, _ := time.Parse("02/01/2006 15:04", "06/09/2024 00:00")
	date3, _ := time.Parse("02/01/2006 15:04", "08/04/2024 00:00")
	date4, _ := time.Parse("02/01/2006 15:04", "04/02/2024 00:00")
	date5, _ := time.Parse("02/01/2006 15:04", "17/08/2024 00:00")
	date6, _ := time.Parse("02/01/2006 15:04", "12/06/2024 00:00")
	date7, _ := time.Parse("02/01/2006 15:04", "03/06/2024 00:00")
	insertedRows := []entities.ActivityRow{
		{119611, "server_horizon", "102.145.229.227", date1, "pxtrpf", "explaoit-public facing"},
		{142280, "address_artichoke", "118.123.166.144", date2, "defender", "valida_accounts"},
		{315061, "server_spray", "18.147.227.44", date3, "crowdstrike", "supply chain compromise"},
		{402618, "server_spark", "8.245.154.104", date4, "pxtrpf", "phising"},
		{657001, "server_serenade", "99.111.27.245", date5, "pxtrpf", "phising"},
		{281682, "name_flare", "15.232.2.167", date6, "crowdstrike_cs", "Replication through removable media"},
		{856468, "script_shrine", "98.157.98.17", date7, "crowdstrike", "phising"},
	}
	s.db.EXPECT().InsertActivity(ctx, gomock.Any(), "some/file", insertedRows)
	importId, rowErrors, err := service.SaveActivityFile(ctx, "some/file", rows)
	s.Require().NoError(err)
	s.Require().Empty(rowErrors)
	s.Require().NotNil(importId)
}
