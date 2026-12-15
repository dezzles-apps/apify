package model

type CatchPerGameBreakdown struct {
	Game    *KeyValuePair `json:"game"`
	Rank    int           `json:"rank"`
	Catches int           `json:"catches"`
}
