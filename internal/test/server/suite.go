package server

import (
	"context"
	"eyesecurity/internal/api"
	"eyesecurity/internal/test/db"
	"eyesecurity/src/app"
	"eyesecurity/src/handlers"
	"eyesecurity/src/models"
	"eyesecurity/test"
	"fmt"
	"log/slog"
	"os"
	"sync"

	"go.uber.org/mock/gomock"
)

type HTTPSuite struct {
	db.Suite
	DB                     *models.DB
	serverShutDownCallBack func()

	// To avoid port conflict between test suite running in parallel, each suite must run a server on a separate port
	HTTPPort int

	ctrl *gomock.Controller
}

func (s *HTTPSuite) SetupSuite() {
	s.Suite.SetupSuite()
	s.setupDB()
	s.setupServer()
}

func (s *HTTPSuite) setupDB() {
	s.DB = models.New(s.Suite.DB)
	fmt.Println("DB in setup db: ", s.DB.DB)
}

func (s *HTTPSuite) setupServer() {
	os.Setenv("DEBUG", "1")
	cfg := &app.Config{}
	cfg.BaseURL = s.getLocalURL("")
	cfg.HTTPPort = s.HTTPPort
	cfg.DB.Dsn = test.DbDsn
	cfg.DB.Automigrate = false
	cfg.Import.FieldSeparator = "	"

	s.ctrl = gomock.NewController(s.T())

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	application := api.NewApplication(
		context.Background(),
		logger,
	)
	deps := app.BuildDependencies(app.Options{
		Config: cfg,
		DB:     s.DB,
		Logger: logger,
	})

	var wg sync.WaitGroup
	wg.Add(1)
	s.serverShutDownCallBack = CreateHTTPServer(
		func(p int) {
			s.HTTPPort = p
			cfg.HTTPPort = p
			wg.Done()
		},
		handlers.Routes(cfg, deps)(application),
	)
	wg.Wait()
}

func (s *HTTPSuite) TearDownSuite() {
	s.DB.Close() //nolint:errcheck
	s.serverShutDownCallBack()
	s.Suite.TearDownSuite()
}
