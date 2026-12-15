package model

type CommonData struct {
	Games           []KeyValuePair `json:"games"`
	Genders         []KeyValuePair `json:"genders"`
	Characteristics []KeyValuePair `json:"characteristics"`
	Natures         []KeyValuePair `json:"natures"`
	Methods         []KeyValuePair `json:"methods"`
}
