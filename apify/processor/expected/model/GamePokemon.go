package model

type GamePokemon struct {
	Pokemon string          `json:"pokemon"`
	Species PokemonSpecies  `json:"species"`
	Details CatchDetails    `json:"details"`
	Ribbons []PokemonRibbon `json:"ribbons"`
}
