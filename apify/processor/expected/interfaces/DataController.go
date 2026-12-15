package interfaces

import (
	"github.com/dezzles-apps/apify/processor/expected/model"
	cmodel "github.com/dezzles-apps/go-common/model"
	"github.com/dezzles-apps/go-common/model/api"
)

type DataController interface {
	GetPokemon(ctx *cmodel.DAContext) (
		statusCode *int,
		response *model.GetPokemonResponse,
		errors api.Error,
	)
	GetCommonData(ctx *cmodel.DAContext) (
		statusCode *int,
		response *model.GetCommonDataResponse,
		errors api.Error,
	)
}
