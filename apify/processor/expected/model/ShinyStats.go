package model

type ShinyStats struct {
	DateRange     DateRange      `json:"dateRange"`
	MonthlyByGame interface{}    `json:"monthlyByGame"`
	GameStats     []GameStat     `json:"gameStats"`
	OverallStats  OverallStats   `json:"overallStats"`
	MonthlyTotals []MonthlyTotal `json:"monthlyTotals"`
	Trends        Trends         `json:"trends"`
}
