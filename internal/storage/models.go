package storage

type Price struct {
	Cents int64   `json:"cents"`
	Time  float64 `json:"time"`
}

type Product struct {
	ID          string   `json:"id"`
	URL         string   `json:"url"`
	Name        string   `json:"name"`
	Marketplace string   `json:"marketplace"`
	ImageURL    string   `json:"imageUrl"`
	Current     *Price   `json:"current"`
	Minimum     *Price   `json:"minimum"`
	Previous    *Price   `json:"previous"`
	LastChecked *float64 `json:"lastChecked"`
	LastStatus  string   `json:"lastStatus"`
	LastDetail  string   `json:"lastDetail,omitempty"`
	Removed     bool     `json:"removed"`
}

type Sample struct {
	Time   float64 `json:"time"`
	Price  *int64  `json:"price"`
	Status string  `json:"status"`
	Detail string  `json:"detail,omitempty"`
}

type Activity struct {
	ProductID   string  `json:"productId"`
	Name        string  `json:"name"`
	Marketplace string  `json:"marketplace"`
	Time        float64 `json:"time"`
	Price       *int64  `json:"price"`
	Status      string  `json:"status"`
	Detail      string  `json:"detail,omitempty"`
}
