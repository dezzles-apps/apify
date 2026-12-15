package model

type GameStreak struct {
	Game          *KeyValuePair `json:"game"`
	StreakLength  int           `json:"streakLength"`
	StartMonth    int           `json:"startMonth"`
	EndMonth      int           `json:"endMonth"`
	TotalInStreak int           `json:"totalInStreak"`
}
