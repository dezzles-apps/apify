package model

type GameStat struct {
	Game                   *KeyValuePair `json:"game"`
	TotalCatches           int           `json:"totalCatches"`
	MonthlyBreakdown       []MonthStats  `json:"monthlyBreakdown"`
	AverageCatchesPerMonth float64       `json:"averageCatchesPerMonth"`
}
