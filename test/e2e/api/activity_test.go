package api_test

import (
	"encoding/json"
	"eyesecurity/internal/test/server"
	"eyesecurity/test/e2e/api"
	"fmt"
	"math/rand"
	"net/http"
	"testing"

	"github.com/stretchr/testify/suite"
)

type saveActivityErrorResponse struct {
	Error     string   `json:"error"`
	RowErrors []string `json:"row_errors"`
}

type saveActivityResponse struct {
	ImportID string `json:"import_id"`
}

type SaveActivityEndpointTestSuite struct {
	server.HTTPSuite
}

func TestSaveActivityEndpointTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(SaveActivityEndpointTestSuite))
}

func (s *SaveActivityEndpointTestSuite) TestSaveActivityWithoutFileNameReturns400() {
	statusCode, response, err := s.CallEndpoint("/api/activity", http.MethodPost)
	s.Require().NoError(err)
	s.Equal(http.StatusBadRequest, statusCode)
	api.ExpectResponse(
		s.GetSuite(),
		&saveActivityErrorResponse{Error: "the file name must not be empty"},
		&saveActivityErrorResponse{},
		response,
	)
}

func (s *SaveActivityEndpointTestSuite) TestSaveActivityWithoutDataReturns400() {
	statusCode, response, err := s.CallEndpoint("/api/activity?file_name=example.csv", http.MethodPost)
	s.Require().NoError(err)
	s.Equal(http.StatusBadRequest, statusCode)
	api.ExpectResponse(
		s.GetSuite(),
		&saveActivityErrorResponse{Error: "the provided file is empty"},
		&saveActivityErrorResponse{},
		response,
	)
}

func (s *SaveActivityEndpointTestSuite) TestSaveActivityWithInvalidDataReturns400() {
	statusCode, response, err := s.CallEndpoint(
		"/api/activity?file_name=example.csv", http.MethodPost,
		server.WithBody(`j a. uau a	u o	o ; ;ou oeuoeauo
aoe	uoea	ueoau`),
	)
	s.Require().NoError(err)
	s.Equal(http.StatusBadRequest, statusCode)
	api.ExpectResponse(
		s.GetSuite(),
		&saveActivityErrorResponse{
			Error: "some rows are invalid",
			RowErrors: []string{
				"Line 1: exactly 6 columns are expected",
			},
		},
		&saveActivityErrorResponse{},
		response,
	)
}

func (s *SaveActivityEndpointTestSuite) TestSaveActivityWithValidDataReturns201() {
	id1 := rand.Int()
	id2 := rand.Int()
	id3 := rand.Int()
	id4 := rand.Int()
	id5 := rand.Int()
	id6 := rand.Int()
	id7 := rand.Int()
	statusCode, response, err := s.CallEndpoint(
		"/api/activity?file_name=example.csv", http.MethodPost,
		server.WithBody(fmt.Sprintf(`id	asset_name	ip	created_utc	source	category
%d	server_horizon	102.145.229.227	27/02/2024 00:00	pxtrpf	explaoit-public facing
%d	address_artichoke	118.123.166.144	06/09/2024 00:00	defender	valida_accounts
%d	server_spray	18.147.227.44	08/04/2024 00:00	crowdstrike	supply chain compromise
%d	server_spark	8.245.154.104	04/02/2024 00:00	pxtrpf	phising
%d	server_serenade	99.111.27.245	17/08/2024 00:00	pxtrpf	phising
%d	name_flare	15.232.2.167	12/06/2024 00:00	crowdstrike_cs	Replication through removable media
%d	script_shrine	98.157.98.17	03/06/2024 00:00	crowdstrike	phising`,

			id1,
			id2,
			id3,
			id4,
			id5,
			id6,
			id7,
		)),
	)
	s.Require().NoError(err)
	s.Equal(http.StatusCreated, statusCode)
	resp := &saveActivityResponse{}
	err = json.Unmarshal(response, resp)
	s.Require().NoError(err)
	s.NotEmpty(resp.ImportID)
}

func ExpectResponse(s *suite.Suite, expected, destination interface{}, response []byte) {
	err := json.Unmarshal(response, destination)
	s.Require().NoError(err)
	s.Equal(expected, destination)
}
