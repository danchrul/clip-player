package twitch

import "time"

type token struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
	ObtainedAt  time.Time
}

type User struct {
	ID          string `json:"id"`
	Login       string `json:"login"`
	DisplayName string `json:"display_name"`
}

type Clip struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	EmbedURL  string    `json:"embed_url"`
	CreatedAt time.Time `json:"created_at"`
	ViewCount int       `json:"view_count"`
}

type helixUsersResp struct {
	Data []User `json:"data"`
}

type helixClipsResp struct {
	Data       []Clip `json:"data"`
	Pagination struct {
		Cursor string `json:"cursor"`
	} `json:"pagination"`
}
