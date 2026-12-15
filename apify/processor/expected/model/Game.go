package model

type Game struct {
	GameKey string        `json:"gameKey"`
	Name    string        `json:"name"`
	Pokemon []GamePokemon `json:"pokemon"`
}
