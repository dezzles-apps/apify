package model

type MonthStats struct {
	Year       int    `json:"year"`
	Month      int    `json:"month"`
	MonthName  string `json:"monthName"`
	Count      int    `json:"count"`
	Cumulative int    `json:"cumulative"`
}
