package api

import (
	"errors"
	"eyesecurity/internal/api"
	"eyesecurity/internal/berror"
	"eyesecurity/internal/request"
	"eyesecurity/internal/response"
	"eyesecurity/src/app"
	"eyesecurity/src/services/activity"
	"net/http"
)

type SaveActivityRequest struct {
}

type SaveActivityResponse struct {
	ImportID  string   `json:"import_id,omitempty"`
	Error     string   `json:"error,omitempty"`
	RowErrors []string `json:"row_errors,omitempty"`
}

func SaveActivity(app *api.Application, config *app.Config, activityService *activity.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var fileName string
		if len(r.URL.Query()["file_name"]) > 0 {
			fileName = r.URL.Query()["file_name"][0]
		}

		// Limit upload size to reduce DoS/memory pressure from oversized inputs.
		r.Body = http.MaxBytesReader(w, r.Body, request.DefaultMaxBodyBytes)

		rows, err := request.DecodeCSV(r, rune(config.Import.FieldSeparator[0]))
		if err != nil {
			if errors.Is(err, request.ErrRequestBodyTooLarge) || errors.Is(err, request.ErrTooManyRows) {
				app.ErrorMessage(w, r, http.StatusRequestEntityTooLarge, err.Error(), nil)
				return
			}
			app.BadRequest(w, r, err)
			return
		}

		importId, rowErrors, err := activityService.SaveActivityFile(r.Context(), fileName, rows)
		if berror.Is(err, activity.ErrInput) {
			err = response.JSON(w, http.StatusBadRequest, SaveActivityResponse{Error: berror.Cause(err).Error(), RowErrors: rowErrors})
			if err != nil {
				app.ServerError(w, r, err)
			}
			return
		} else if err != nil {
			app.ServerError(w, r, err)
			return
		}

		err = response.JSON(w, http.StatusCreated, SaveActivityResponse{
			ImportID:  importId.String(),
			RowErrors: rowErrors,
		})
		if err != nil {
			app.ServerError(w, r, err)
			return
		}
	})
}
