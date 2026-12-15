package model

type CatchDetails struct {
	Nickname       string        `json:"nickname"`
	CaughtAt       string        `json:"caughtAt"`
	Nature         KeyValuePair  `json:"nature"`
	Characteristic KeyValuePair  `json:"characteristic"`
	Level          int           `json:"level"`
	Notes          string        `json:"notes"`
	Shiny          bool          `json:"shiny"`
	Game           *KeyValuePair `json:"game"`
	Gender         *KeyValuePair `json:"gender"`
	Method         *KeyValuePair `json:"method"`
}
