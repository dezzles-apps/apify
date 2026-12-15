package model

type OverallStats struct {
	TotalShiniesCaught int                     `json:"totalShiniesCaught"`
	AveragePerMonth    float64                 `json:"averagePerMonth"`
	CatchesPerGame     []CatchPerGameBreakdown `json:"catchesPerGame"`
	TotalGamesPlayed   int                     `json:"totalGamesPlayed"`
}
