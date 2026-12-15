package model

type Trends struct {
	UpwardTrend      []GameTrend   `json:"upwardTrend"`
	DownwardTrend    []GameTrend   `json:"downwardTrend"`
	MostActive       *KeyValuePair `json:"mostActive"`
	MostActiveCount  int           `json:"mostActiveCount"`
	LeastActive      *KeyValuePair `json:"leastActive"`
	LeastActiveCount int           `json:"leastActiveCount"`
	Streaks          []GameStreak  `json:"streaks"`
}
