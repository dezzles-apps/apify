package model

type ShinyPokemon struct {
	ShinyId int            `json:"shinyId"`
	Species PokemonSpecies `json:"species"`
	Details CatchDetails   `json:"details"`
}
