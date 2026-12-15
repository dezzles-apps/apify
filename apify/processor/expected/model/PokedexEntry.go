package model

type PokedexEntry struct {
	PokedexNo PokedexNumber `json:"pokedexNo"`
	Pokemon   string        `json:"pokemon"`
	Caught    bool          `json:"caught"`
	SpriteRef string        `json:"spriteRef"`
}
