package model

type MonthlyTotal struct {
	Month             int           `json:"month"`
	MonthName         string        `json:"monthName"`
	TotalCatches      int           `json:"totalCatches"`
	GamesContributing int           `json:"gamesContributing"`
	TopGame           *KeyValuePair `json:"topGame"`
	TopGameCount      int           `json:"topGameCount"`
}
