package enrichment

import (
	"context"
	"errors"
	"eyesecurity/internal/berror"
	"eyesecurity/src/entities"
	"eyesecurity/src/upstreams"
	"fmt"
	"log/slog"
)

// mockable enrichment.go

const errSourceEnrichment = "enrichment"

var (
	ErrEnrichActivities          = errors.New("enriching activity rows")
	ErrGettingActivitiesToEnrich = errors.New("getting activities to enrich")
	ErrEnriching                 = errors.New("calling enriching service")
	ErrSavingEnrichedData        = errors.New("saving enriched data")
)

type EnrichmentModel interface {
	GetActivityToEnrich(ctx context.Context, batchSize int) ([]entities.ActivityRow, error)
	SaveEnrichedData(ctx context.Context, id string, data entities.EnrichedActivityRow) error
	MarkRowAsErrored(ctx context.Context, id, errorSource, errorMessage string) error
	RevertRowAsCreated(ctx context.Context, id string) error
}

type EnrichmentUpstream interface {
	Enrich(ctx context.Context, id int, asset string, ip string, category string) (*entities.EnrichedActivityRow, error)
}

type Service struct {
	logger    *slog.Logger
	batchSize int
	model     EnrichmentModel
	upstream  EnrichmentUpstream
}

func NewService(logger *slog.Logger, enrichmentUpstream EnrichmentUpstream, enrichmentModel EnrichmentModel, batchSize int) *Service {

	return &Service{
		logger:    logger,
		batchSize: batchSize,
		model:     enrichmentModel,
		upstream:  enrichmentUpstream,
	}
}

// EnrichActivities fetches batchSize activity rows to be enriched, calls the enrichment service for each of them and
// stores the result in the database.
func (s *Service) EnrichActivities(ctx context.Context) error {
	activityRows, err := s.model.GetActivityToEnrich(ctx, s.batchSize)
	if err != nil {
		s.logger.Error("Failed fetching activity rows to enrich", "error", err.Error())
		return berror.New(ErrEnrichActivities, ErrGettingActivitiesToEnrich, err)
	}

	s.logger.Debug(fmt.Sprintf("Enrich %d activities rows", len(activityRows)))
	for _, row := range activityRows {
		s.logger.Debug("Enrich activity row", "row_identifier", row.Identifier(), "id", row.ID)
		enriched, err := s.upstream.Enrich(ctx, row.ID, row.AssetName, row.IP, row.Category)
		if err != nil {
			s.logger.Error("Failed enriching activity row", "row_identifier", row.Identifier(), "id", row.ID, "error", err.Error())
			if berror.Is(err, upstreams.ErrBadRequest) {
				err = s.model.MarkRowAsErrored(ctx, row.Identifier(), errSourceEnrichment, berror.Cause(err).Error())
			} else {
				// Transient failures (network/outage/5xx) revert the row to `created`
				// so it can be picked up again on the next run.
				err = s.model.RevertRowAsCreated(ctx, row.Identifier())
			}
			if err != nil {
				s.logger.Error("Failed updating activity row status", "row_identifier", row.Identifier(), "error", err.Error())
			}
			continue
		}
		if enriched == nil {
			s.logger.Error("Enrichment service returned no data", "row_identifier", row.Identifier(), "id", row.ID)
			if err := s.model.RevertRowAsCreated(ctx, row.Identifier()); err != nil {
				s.logger.Error("Failed updating activity row status", "row_identifier", row.Identifier(), "error", err.Error())
			}
			continue
		}

		s.logger.Debug("Save enriched activity row", "row_identifier", row.Identifier(), "id", row.ID)
		err = s.model.SaveEnrichedData(ctx, row.Identifier(), *enriched)
		if err != nil {
			s.logger.Error("Failed saving enriched activity row", "row_identifier", row.Identifier(), "id", row.ID, "error", err.Error())
			continue
		}
	}
	return nil
}
