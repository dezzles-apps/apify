package model

type AllPokemon struct {
	Pokemon string         `json:"pokemon"`
	Species PokemonSpecies `json:"species"`
	Details CatchDetails   `json:"details"`
	Current int            `json:"current"`
	Total   int            `json:"total"`
}
